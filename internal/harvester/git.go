package harvester

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// gitBudget bounds the preflight and, separately, the commands after it. A git
// process can take more than 100ms to start on Windows, and a command cut off
// by the deadline drops its section from the context without an error.
const gitBudget = 5 * time.Second

// CollectGit is the harvester hot path. Use DiagnoseGit when you need the
// underlying error (e.g. `inflate doctor`).
func CollectGit(dir string) (string, bool) {
	out, ok, _ := DiagnoseGit(dir)
	return out, ok
}

// DiagnoseGit returns context bundle text, ok flag, and the underlying error.
// On success, error is nil. On failure, ok is false and error explains why.
func DiagnoseGit(dir string) (string, bool, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", false, err
	}
	// Refuse to run git anywhere without a .git entry (a directory, or the
	// gitfile of a linked worktree).
	if info, statErr := os.Stat(filepath.Join(dir, ".git")); statErr != nil || (!info.IsDir() && !info.Mode().IsRegular()) {
		return "", false, fmt.Errorf("git context unavailable: %w", errNoGitDir)
	}
	if _, err := exec.LookPath("git"); err != nil {
		return "", false, fmt.Errorf("git not on PATH: %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitBudget)
	defer cancel()

	// Let git confirm it accepts this repo (ownership check) before anything
	// that reads repository state.
	if err := gitCheckOwner(ctx, dir, fixedPairs); err != nil {
		return "", false, err
	}
	// Preflight: the repo must not override any fixed setting.
	out, err := gitRun(ctx, dir, fixedPairs, "config", "--list", "-z", "--show-scope")
	if err != nil {
		return "", false, fmt.Errorf("git context unavailable: %w", err)
	}
	recs, err := parseConfigList([]byte(out))
	if err != nil {
		return "", false, fmt.Errorf("git context unavailable: %w", err)
	}
	if err := checkFixed(recs, fixedPairs); err != nil {
		return "", false, fmt.Errorf("git context unavailable: %w", err)
	}
	derived, err := derivePairs(recs)
	if err != nil {
		return "", false, fmt.Errorf("git context unavailable: %w", err)
	}
	pairs := append(fixedPairs, derived...)

	ctx, cancel = context.WithTimeout(context.Background(), gitBudget)
	defer cancel()

	branch, branchErr := gitRun(ctx, dir, pairs, "rev-parse", "--abbrev-ref", "HEAD")
	if branchErr != nil {
		return "", false, branchErr
	}
	log, logErr := gitRun(ctx, dir, pairs, "log", "--oneline", "-3")
	stat, statErr := gitRun(ctx, dir, pairs, "diff", "--ignore-submodules=all", "--stat", "--no-ext-diff", "--no-textconv")
	mods, modsErr := gitRun(ctx, dir, pairs, "diff", "--ignore-submodules=all", "--name-only", "--no-ext-diff", "--no-textconv")
	staged, stagedErr := gitRun(ctx, dir, pairs, "diff", "--ignore-submodules=all", "--cached", "--name-only", "--no-ext-diff", "--no-textconv")
	// `git status --porcelain` surfaces untracked files (which `git diff`
	// would miss) without flooding the LLM with the full status header.
	porcelain, porcelainErr := gitRun(ctx, dir, pairs, "status", "--ignore-submodules=all", "--porcelain", "--untracked-files=normal")

	// Remember which optional sections failed; the text stays useful but the
	// caller must learn that context is partial.
	var missing []string
	if logErr != nil {
		missing = append(missing, "recent commits")
	}
	if statErr != nil {
		missing = append(missing, "diff stat")
	}
	if modsErr != nil {
		missing = append(missing, "modified")
	}
	if stagedErr != nil {
		missing = append(missing, "staged")
	}
	if porcelainErr != nil {
		missing = append(missing, "untracked")
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "branch: %s\n", strings.TrimSpace(branch))
	if log = strings.TrimSpace(log); log != "" {
		fmt.Fprintf(&sb, "recent commits:\n%s\n", log)
	}
	if stat = strings.TrimSpace(stat); stat != "" {
		fmt.Fprintf(&sb, "diff stat:\n%s\n", stat)
	}
	if staged = strings.TrimSpace(staged); staged != "" {
		fmt.Fprintf(&sb, "staged:\n%s\n", staged)
	}
	if mods = strings.TrimSpace(mods); mods != "" {
		fmt.Fprintf(&sb, "modified:\n%s\n", mods)
	}
	porcelain = strings.TrimSpace(porcelain)
	if untracked := untrackedOnly(porcelain); untracked != "" {
		fmt.Fprintf(&sb, "untracked:\n%s\n", untracked)
	}
	if len(missing) > 0 {
		names := strings.Join(missing, ", ")
		fmt.Fprintf(&sb, "incomplete: %s could not be read\n", names)
		return sb.String(), true, fmt.Errorf("git context incomplete: %s", names)
	}
	return sb.String(), true, nil
}

// untrackedOnly extracts just the untracked file paths from
// `git status --porcelain` output. Each porcelain line has format:
//
//	XY filename
//
// where XY is the status code; `??` is the marker for untracked. This
// keeps the LLM-visible context focused: tracked file changes are already
// surfaced via `git diff --name-only` / `--stat`.
func untrackedOnly(porcelain string) string {
	if porcelain == "" {
		return ""
	}
	var out []string
	for _, line := range strings.Split(porcelain, "\n") {
		if strings.HasPrefix(line, "?? ") {
			out = append(out, strings.TrimPrefix(line, "?? "))
		}
	}
	if len(out) > 10 {
		out = out[:10]
	}
	return strings.Join(out, "\n")
}

// gitRun runs one git subcommand in dir with pinned paths and the given
// config pairs, and returns its raw stdout.
func gitRun(ctx context.Context, dir string, pairs []gitPair, args ...string) (string, error) {
	// Pin the repository paths and disable the lock-taking fast paths, so no
	// repo-side setting can redirect git at another tree or run hooks.
	argv := append([]string{
		"--no-pager",
		"--git-dir=" + filepath.Join(dir, ".git"),
		"--work-tree=" + dir,
		"--no-optional-locks",
	}, args...)
	cmd := exec.CommandContext(ctx, "git", argv...)
	cmd.Dir = dir
	cmd.Env = gitEnv(pairs)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

// gitCheckOwner runs a bare rev-parse so git discovers the repo itself and
// applies its safe.directory ownership check; explicit --git-dir would skip
// that check. Stdout is ignored; any failure means git will not read the repo.
func gitCheckOwner(ctx context.Context, dir string, pairs []gitPair) error {
	cmd := exec.CommandContext(ctx, "git", "--no-pager", "--no-optional-locks", "rev-parse", "--git-dir")
	cmd.Dir = dir
	cmd.Env = gitEnv(pairs)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git context unavailable: %s: %w", strings.TrimSpace(stderr.String()), errGitRefused)
	}
	return nil
}

type gitPair struct{ Key, Value string }

type configRecord struct {
	Scope, Key, Value string
	HasValue          bool
}

var (
	errNoGitDir            = errors.New("no .git entry")
	errOverrideNotHonoured = errors.New("override not honoured")
	errGitRefused          = errors.New("git refused")
	errTooManyFilters      = errors.New("too many filter drivers and protocol names in the repository config")
)

// fixedPairs pins settings the repo must not override: no monitor hook,
// no signature verification on the log, and this one keeps git diff from
// rewriting the index.
var fixedPairs = []gitPair{{"core.fsmonitor", "false"}, {"log.showSignature", "false"}, {"diff.autoRefreshIndex", "false"}, {"protocol.allow", "never"}}

// gitEnvFilter strips inherited GIT_* variables so a parent process cannot
// redirect git; the three config-location switches stay.
var gitEnvFilter = func(env []string) []string {
	var out []string
	for _, e := range env {
		name, _, _ := strings.Cut(e, "=")
		if upper := strings.ToUpper(name); strings.HasPrefix(upper, "GIT_") &&
			upper != "GIT_CONFIG_GLOBAL" && upper != "GIT_CONFIG_SYSTEM" && upper != "GIT_CONFIG_NOSYSTEM" {
			continue
		}
		out = append(out, e)
	}
	return out
}

// gitEnv builds the environment for a git process: the filtered inherited
// environment plus the config pairs injected as command-scope settings.
func gitEnv(pairs []gitPair) []string {
	env := gitEnvFilter(os.Environ())
	env = append(env, "GIT_OPTIONAL_LOCKS=0", "GIT_CONFIG_COUNT="+strconv.Itoa(len(pairs)))
	for i, p := range pairs {
		env = append(env,
			"GIT_CONFIG_KEY_"+strconv.Itoa(i)+"="+p.Key,
			"GIT_CONFIG_VALUE_"+strconv.Itoa(i)+"="+p.Value)
	}
	return env
}

// derivePairs reads the repo's parsed config listing and returns extra config
// pairs to pin on top of fixedPairs. For every filter.<name>.<var> key whose
// record scope is "local" or "worktree" (the leading "filter" compared
// case-insensitively; <name> is everything between the first and last dot,
// kept byte for byte, including the empty name of [filter ""]; keys with
// only one dot have no name and are ignored),
// it pins the filter driver to a no-op by returning, per distinct name in
// order of first appearance: filter.<name>.clean="", smudge="",
// process="", required="false".
//
// It also returns, for every listed key protocol.<name>.allow in any scope
// other than "command" (system, global, local, worktree; the section
// "protocol" and the variable "allow" compared case-insensitively), the pair
// protocol.<name>.allow="never", one pair per distinct name, again in order
// of first appearance. More than 64 distinct names in total across filter
// and protocol names yields errTooManyFilters and a nil slice.
func derivePairs(recs []configRecord) ([]gitPair, error) {
	seen := map[string]bool{}
	protoSeen := map[string]bool{}
	var names []string
	for _, r := range recs {
		if r.Scope != "local" && r.Scope != "worktree" {
			continue
		}
		first := strings.Index(r.Key, ".")
		last := strings.LastIndex(r.Key, ".")
		if first < 0 || first == last {
			continue
		}
		if !strings.EqualFold(r.Key[:first], "filter") {
			continue
		}
		name := r.Key[first+1 : last]
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	var protoNames []string
	for _, r := range recs {
		if r.Scope == "command" {
			continue
		}
		first := strings.Index(r.Key, ".")
		last := strings.LastIndex(r.Key, ".")
		if first < 0 || first == last {
			continue
		}
		if !strings.EqualFold(r.Key[:first], "protocol") || !strings.EqualFold(r.Key[last+1:], "allow") {
			continue
		}
		name := r.Key[first+1 : last]
		if protoSeen[name] {
			continue
		}
		protoSeen[name] = true
		protoNames = append(protoNames, name)
	}
	if len(names)+len(protoNames) > 64 {
		return nil, errTooManyFilters
	}
	var out []gitPair
	for _, name := range names {
		out = append(out,
			gitPair{"filter." + name + ".clean", ""},
			gitPair{"filter." + name + ".smudge", ""},
			gitPair{"filter." + name + ".process", ""},
			gitPair{"filter." + name + ".required", "false"})
	}
	for _, name := range protoNames {
		out = append(out, gitPair{"protocol." + name + ".allow", "never"})
	}
	return out, nil
}

// parseConfigList reads the NUL-framed output of `config --list -z
// --show-scope` into records, in stream order.
func parseConfigList(out []byte) ([]configRecord, error) {
	if len(out) == 0 {
		return nil, nil
	}
	if out[len(out)-1] != 0 {
		return nil, fmt.Errorf("config listing lacks its final NUL: %w", errOverrideNotHonoured)
	}
	tok := strings.Split(string(out[:len(out)-1]), "\x00")
	if len(tok)%2 != 0 {
		return nil, fmt.Errorf("config listing has an odd token count: %w", errOverrideNotHonoured)
	}
	var recs []configRecord
	for i := 0; i+1 < len(tok); i += 2 {
		scope, entry := tok[i], tok[i+1]
		switch scope {
		case "system", "global", "local", "worktree", "command":
		default:
			return nil, fmt.Errorf("config listing has unknown scope %q: %w", scope, errOverrideNotHonoured)
		}
		if entry == "" {
			return nil, fmt.Errorf("config listing has an empty entry: %w", errOverrideNotHonoured)
		}
		key, value, has := strings.Cut(entry, "\n")
		if key == "" {
			return nil, fmt.Errorf("config listing has an empty key: %w", errOverrideNotHonoured)
		}
		recs = append(recs, configRecord{scope, key, value, has})
	}
	return recs, nil
}

// normKey folds a config key: section and variable lower-cased, subsection
// as printed.
func normKey(key string) string {
	first := strings.Index(key, ".")
	last := strings.LastIndex(key, ".")
	if first < 0 || last < 0 {
		return strings.ToLower(key)
	}
	if first == last {
		return strings.ToLower(key[:first]) + "." + strings.ToLower(key[first+1:])
	}
	return strings.ToLower(key[:first]) + "." + key[first+1:last] + "." + strings.ToLower(key[last+1:])
}

// checkFixed requires that each fixed pair's last listing record is our own
// command-scope override with the pinned value.
func checkFixed(recs []configRecord, fixed []gitPair) error {
	for _, pair := range fixed {
		want := normKey(pair.Key)
		var last *configRecord
		for i := range recs {
			if normKey(recs[i].Key) == want {
				last = &recs[i]
			}
		}
		if last == nil || last.Scope != "command" || !last.HasValue || last.Value != pair.Value {
			return fmt.Errorf("setting %s is not pinned by us: %w", pair.Key, errOverrideNotHonoured)
		}
	}
	return nil
}
