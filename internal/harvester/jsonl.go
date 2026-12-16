package harvester

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	maxEvents     = 200
	maxAsstMsgs   = 3
	maxJSONLBytes = 4000 // approximate token cap
)

type jsonlEvent struct {
	Type    string `json:"type"`
	Message struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	Timestamp string `json:"timestamp"`
}

var (
	filePathRE   = regexp.MustCompile(`[\w./\-]+\.(go|rs|py|ts|tsx|js|jsx|toml|yaml|yml|md|json|sh|sql|c|h|cpp|java|kt|swift)\b(:\d+)?`)
	stackTraceRE = regexp.MustCompile(`(?m)^[^a-z\n]*\b(panicked|Traceback|Error|Exception|panic:|fatal)\b.*$`)
)

// CollectJSONL is the harvester hot path. Use DiagnoseJSONL when you need the
// underlying error (e.g. `inflate doctor`).
func CollectJSONL(dir string) (string, bool) {
	out, ok, _ := DiagnoseJSONL(dir)
	return out, ok
}

// CollectJSONLForSession is the session-aware variant. It first asks
// FindActiveSessionJSONL for the JSONL of the live Claude Code session whose
// cwd matches projectDir; if there is no such session, it falls back to the
// newest JSONL under projectsRoot/<hash>/. The fallback preserves v0.1.1
// behavior when Claude Code isn't running but the user still wants context.
func CollectJSONLForSession(projectDir, sessionsDir, projectsRoot string) (string, int, bool) {
	if path, ok, _ := FindActiveSessionJSONL(projectDir, sessionsDir, projectsRoot); ok {
		out, n, ok, _ := diagnoseJSONLPath(path)
		if ok {
			return out, n, true
		}
	}
	if path, ok := newestJSONL(filepath.Join(projectsRoot, ProjectDirName(projectDir))); ok {
		out, n, ok, _ := diagnoseJSONLPath(path)
		return out, n, ok
	}
	return "", 0, false
}

// DiagnoseJSONL tails the most-recently-modified *.jsonl file in dir and
// returns a compact context block, ok flag, and the underlying error.
// ok=false with a non-nil error means no JSONL files exist or they are empty.
func DiagnoseJSONL(dir string) (string, bool, error) {
	path, ok := newestJSONL(dir)
	if !ok {
		return "", false, fmt.Errorf("no *.jsonl files in %s (Claude Code session not started here yet)", dir)
	}
	out, _, ok2, err := diagnoseJSONLPath(path)
	return out, ok2, err
}

// diagnoseJSONLPath reads a single JSONL file and renders the same compact
// context block DiagnoseJSONL produces. Used by CollectJSONLForSession when
// the active-session picker pinpoints a specific transcript.
func diagnoseJSONLPath(path string) (string, int, bool, error) {
	events := readLastEvents(path, maxEvents)
	if len(events) == 0 {
		return "", 0, false, fmt.Errorf("%s has no parseable events", path)
	}

	// We deliberately drop "recent user prompts" from the summary.
	// User prompts include rejected proposals, off-topic questions,
	// and exploratory framing that the LLM tends to flatten into
	// past-tense facts ("the user is using docs/BACKLOG.md") even
	// when the proposal was discussed-and-rejected. Assistant replies
	// are kept because they more often capture decisions and
	// references that actually grounded.
	var sb strings.Builder
	files := map[string]struct{}{}
	traces := []string{}
	asst := []string{}
	scrubCount := 0

	for _, e := range events {
		text := contentToText(e.Message.Content)
		if text == "" {
			continue
		}
		text, n := Scrub(text)
		scrubCount += n
		for _, m := range filePathRE.FindAllString(text, -1) {
			files[m] = struct{}{}
		}
		for _, m := range stackTraceRE.FindAllString(text, -1) {
			traces = append(traces, m)
		}
		if e.Message.Role == "assistant" {
			asst = append(asst, text)
		}
	}

	if len(files) > 0 {
		fmt.Fprintln(&sb, "files referenced:")
		for f := range files {
			fmt.Fprintf(&sb, "  %s\n", f)
		}
	}
	if len(traces) > 0 {
		fmt.Fprintln(&sb, "errors / stack traces:")
		for _, t := range traces {
			fmt.Fprintf(&sb, "  %s\n", t)
		}
	}
	if a := lastN(asst, maxAsstMsgs); len(a) > 0 {
		fmt.Fprintln(&sb, "recent assistant replies:")
		for _, m := range a {
			fmt.Fprintf(&sb, "  - %s\n", truncate(m, 200))
		}
	}

	out := sb.String()
	if len(out) > maxJSONLBytes {
		out = out[:maxJSONLBytes] + "\n…(truncated)\n"
	}
	return out, scrubCount, true, nil
}

func newestJSONL(dir string) (string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	type ent struct {
		path  string
		mtime int64
	}
	var jsonls []ent
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		jsonls = append(jsonls, ent{filepath.Join(dir, e.Name()), info.ModTime().UnixNano()})
	}
	if len(jsonls) == 0 {
		return "", false
	}
	sort.Slice(jsonls, func(i, j int) bool { return jsonls[i].mtime > jsonls[j].mtime })
	return jsonls[0].path, true
}

func readLastEvents(path string, n int) []jsonlEvent {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	ring := make([]jsonlEvent, 0, n)
	for scanner.Scan() {
		var e jsonlEvent
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			continue // tolerate truncated last line / malformed
		}
		if len(ring) < n {
			ring = append(ring, e)
		} else {
			copy(ring, ring[1:])
			ring[n-1] = e
		}
	}
	return ring
}

func contentToText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	// Content can be either a plain string or an array of content blocks.
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &blocks); err == nil {
		var sb strings.Builder
		for _, b := range blocks {
			if b.Type == "text" {
				sb.WriteString(b.Text)
				sb.WriteString("\n")
			}
		}
		return sb.String()
	}
	return ""
}

func lastN(s []string, n int) []string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
