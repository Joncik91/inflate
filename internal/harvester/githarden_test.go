package harvester

import (
	"bytes"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGitHardenIgnoresRepoMonitorHook(t *testing.T) {
	needUnix(t)
	repo, ran := newFsmonitorRepo(t, gitSandbox(t))
	control(t, repo, ran, "status", "--porcelain")

	out, ok, err := DiagnoseGit(repo)
	if !ok || !strings.Contains(out, "main") {
		t.Fatalf("DiagnoseGit: ok=%v err=%v out=%q", ok, err, out)
	}
	if fired(ran) {
		t.Fatal("DiagnoseGit ran the repo's monitor script")
	}
	got, ok := CollectGit(repo)
	if !ok || !strings.Contains(got, "main") {
		t.Fatalf("CollectGit: ok=%v out=%q", ok, got)
	}
	if fired(ran) {
		t.Fatal("CollectGit ran the repo's monitor script")
	}
}

// signHead replaces HEAD with the same commit carrying a signature header.
func signHead(t *testing.T, dir string) {
	t.Helper()
	body := gitSetup(t, dir, "", "cat-file", "commit", "HEAD")
	head, msg, ok := strings.Cut(body, "\n\n")
	if !ok {
		t.Fatalf("unexpected commit object: %q", body)
	}
	signed := head + "\ngpgsig -----BEGIN PGP SIGNATURE-----\n \n abcd\n -----END PGP SIGNATURE-----\n\n" + msg + "\n"
	id := gitSetup(t, dir, signed, "hash-object", "-t", "commit", "-w", "--stdin")
	gitSetup(t, dir, "", "update-ref", "HEAD", id)
}

func TestGitHardenIgnoresRepoSignatureProgram(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newRepo(t, repo)
	signHead(t, repo)
	script, ran := marker(t, root, "verify")
	gitSetup(t, repo, "", "config", "log.showSignature", "true")
	gitSetup(t, repo, "", "config", "gpg.program", script)
	control(t, repo, ran, "log", "--oneline", "-3")

	out, ok, err := DiagnoseGit(repo)
	if fired(ran) {
		t.Fatal("DiagnoseGit ran the repo's signature program")
	}
	if !ok || !strings.Contains(out, "first subject") {
		t.Fatalf("ok=%v err=%v out=%q", ok, err, out)
	}
}

func TestGitHardenBareLayoutRunsNoGit(t *testing.T) {
	root := gitSandbox(t)
	dir := filepath.Join(root, "bare")
	gitSetup(t, root, "", "init", "-q", "--bare", "-b", "main", dir)
	tree := gitSetup(t, dir, "", "mktree")
	commit := gitSetup(t, dir, "", "commit-tree", tree, "-m", "bare subject")
	gitSetup(t, dir, "", "update-ref", "refs/heads/main", commit)

	var ran string
	var calls func() []string
	if isUnix() {
		var script string
		signHead(t, dir)
		script, ran = marker(t, root, "verify")
		gitSetup(t, dir, "", "config", "log.showSignature", "true")
		gitSetup(t, dir, "", "config", "gpg.program", script)
		control(t, dir, ran, "log", "--oneline", "-3")
		calls = fakeGit(t, root, "")
	}

	_, ok, err := DiagnoseGit(dir)
	if ok || !errors.Is(err, errNoGitDir) {
		t.Fatalf("ok=%v err=%v, want errNoGitDir", ok, err)
	}
	if calls != nil {
		if got := calls(); len(got) != 0 {
			t.Fatalf("git ran in a folder without .git: %v", got)
		}
		if fired(ran) {
			t.Fatal("the signature program ran")
		}
	}
}

func TestGitHardenRefusesUnlessOverridesInCommandScope(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newRepo(t, repo)
	calls := fakeGit(t, root, `printf 'local\000core.fsmonitor\nfalse\000local\000log.showsignature\nfalse\000local\000diff.autorefreshindex\nfalse\000'`)

	_, ok, err := DiagnoseGit(repo)
	if ok || !errors.Is(err, errOverrideNotHonoured) {
		t.Fatalf("ok=%v err=%v, want errOverrideNotHonoured", ok, err)
	}
	got := calls()
	if len(got) != 2 || !strings.HasSuffix(got[0], "rev-parse --git-dir") || !strings.Contains(got[1], "config --list") {
		t.Fatalf("calls = %q, want the ownership call then the config listing", got)
	}
}

// injectedMonitor sets a command-line style config variable in the environment.
func injectedMonitor(t *testing.T) (repo, ran string) {
	t.Helper()
	root := gitSandbox(t)
	repo = filepath.Join(root, "repo")
	newRepo(t, repo)
	modify(t, repo)
	script, ran := marker(t, root, "monitor")
	t.Setenv("GIT_CONFIG_PARAMETERS", "'core.fsmonitor'='"+script+"'")
	control(t, repo, ran, "status", "--porcelain")
	return repo, ran
}

func TestGitHardenDropsInheritedGitVars(t *testing.T) {
	needUnix(t)
	repo, ran := injectedMonitor(t)
	out, ok, err := DiagnoseGit(repo)
	if fired(ran) {
		t.Fatal("an inherited GIT_ variable reached git")
	}
	if !ok {
		t.Fatalf("ok=false err=%v out=%q", err, out)
	}
}

func TestGitHardenRefusesBeatenOverride(t *testing.T) {
	needUnix(t)
	repo, ran := injectedMonitor(t)
	swapEnvFilter(t, func(env []string) []string { return slices.Clone(env) })
	_, ok, err := DiagnoseGit(repo)
	if ok || !errors.Is(err, errOverrideNotHonoured) {
		t.Fatalf("ok=%v err=%v, want errOverrideNotHonoured", ok, err)
	}
	if fired(ran) {
		t.Fatal("the injected script ran")
	}
}

func TestGitHardenLeavesIndexAlone(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newRepo(t, repo)
	// Same bytes, new timestamp: a plain status would refresh the index.
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(repo, "tracked.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(repo, ".git", "index")
	read := func() ([]byte, time.Time) {
		data, err := os.ReadFile(index)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(index)
		if err != nil {
			t.Fatal(err)
		}
		return data, info.ModTime()
	}
	data, mtime := read()
	if _, ok, err := DiagnoseGit(repo); !ok {
		t.Fatalf("ok=false err=%v", err)
	}
	after, afterTime := read()
	if !bytes.Equal(data, after) || !mtime.Equal(afterTime) {
		t.Fatal("DiagnoseGit rewrote the index")
	}
	gitSetup(t, repo, "", "status", "--porcelain")
	if live, _ := read(); bytes.Equal(data, live) {
		t.Fatal("fixture is not live: a plain status did not rewrite the index")
	}
}

func normalRepo(t *testing.T, root string) string {
	t.Helper()
	repo := filepath.Join(root, "repo")
	newRepo(t, repo)
	modify(t, repo)
	mustWrite(t, filepath.Join(repo, "fresh.txt"), "new\n", 0o644)
	gitSetup(t, repo, "", "config", "x.note", "a\nb\nc")
	return repo
}

func TestGitHardenKeepsNormalRepoContext(t *testing.T) {
	out, ok, err := DiagnoseGit(normalRepo(t, gitSandbox(t)))
	if !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	for _, want := range []string{"branch: main\n", "first subject", "diff stat:\n", "modified:\ntracked.txt\n", "untracked:\nfresh.txt\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestGitHardenReadsLinkedWorktree(t *testing.T) {
	root := gitSandbox(t)
	repo := normalRepo(t, root)
	wt := filepath.Join(root, "wt")
	gitSetup(t, repo, "", "worktree", "add", "-q", "-b", "other", wt)
	out, ok, err := DiagnoseGit(wt)
	if !ok || !strings.Contains(out, "branch: other\n") {
		t.Fatalf("ok=%v err=%v out=%q", ok, err, out)
	}
}

const listExample = "local\x00x.multi\na\nb\x00local\x00x.flag\x00command\x00core.fsmonitor\nfalse\x00command\x00log.showsignature\nfalse\x00command\x00diff.autorefreshindex\nfalse\x00command\x00protocol.allow\nnever\x00"

func TestParseConfigListByteExample(t *testing.T) {
	want := []configRecord{
		{"local", "x.multi", "a\nb", true},
		{"local", "x.flag", "", false},
		{"command", "core.fsmonitor", "false", true},
		{"command", "log.showsignature", "false", true},
		{"command", "diff.autorefreshindex", "false", true},
		{"command", "protocol.allow", "never", true},
	}
	recs, err := parseConfigList([]byte(listExample))
	if err != nil || !slices.Equal(recs, want) {
		t.Fatalf("recs=%#v err=%v", recs, err)
	}
	pairs := []gitPair{{"core.fsmonitor", "false"}, {"log.showSignature", "false"}, {"diff.autoRefreshIndex", "false"}, {"protocol.allow", "never"}}
	if !slices.Equal(fixedPairs, pairs) {
		t.Errorf("fixedPairs = %v, want %v", fixedPairs, pairs)
	}
	if err := checkFixed(recs, pairs); err != nil {
		t.Errorf("checkFixed: %v", err)
	}
	beaten, err := parseConfigList([]byte(listExample + "local\x00core.fsmonitor\n/tmp/m\x00"))
	if err != nil {
		t.Fatal(err)
	}
	if err := checkFixed(beaten, pairs); !errors.Is(err, errOverrideNotHonoured) {
		t.Errorf("later local record accepted: %v", err)
	}
	if _, err := parseConfigList([]byte(listExample[:len(listExample)-1])); !errors.Is(err, errOverrideNotHonoured) {
		t.Errorf("missing final NUL accepted: %v", err)
	}
}

// refRecords is the reference reading of a well-formed listing.
func refRecords(stream string) []configRecord {
	var recs []configRecord
	if stream == "" {
		return recs
	}
	tok := strings.Split(strings.TrimSuffix(stream, "\x00"), "\x00")
	for i := 0; i+1 < len(tok); i += 2 {
		key, value, has := strings.Cut(tok[i+1], "\n")
		recs = append(recs, configRecord{tok[i], key, value, has})
	}
	return recs
}

func TestParseConfigListGenerated(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	pairs := []gitPair{{"core.fsmonitor", "false"}, {"log.showSignature", "false"}, {"diff.autoRefreshIndex", "false"}, {"protocol.allow", "never"}}
	scopes := []string{"system", "global", "local", "worktree", "command"}
	keys := []string{"user.name", "x.flag", `filter.a b.clean`, `filter.L="q".smudge`, "protocol.ext.allow", "protocol.allow", "url.é/ü.insteadof", "core.pager"}
	values := []string{"", "v", "false", "a b", "k=v", `"q"`, "é", "\r\t", " trailing "}
	fixedKeys := []string{"core.fsmonitor", "log.showsignature", "diff.autorefreshindex", "protocol.allow"}
	fixedValue := map[string]string{"core.fsmonitor": "false", "log.showsignature": "false", "diff.autorefreshindex": "false", "protocol.allow": "never"}
	pick := func(list []string) string { return list[rng.Intn(len(list))] }
	value := func() string {
		if rng.Intn(10) < 3 {
			return pick(values) + "\n" + pick(values) + strings.Repeat("\nz", rng.Intn(3))
		}
		return pick(values)
	}
	record := func(scope, key string) string {
		if rng.Intn(10) == 0 {
			return scope + "\x00" + key + "\x00"
		}
		return scope + "\x00" + key + "\n" + value() + "\x00"
	}
	accepted, rejected := 0, 0
	for n := range 500 {
		var parts []string
		for range rng.Intn(8) {
			key := pick(keys)
			if rng.Intn(4) == 0 {
				key = pick(fixedKeys)
			}
			parts = append(parts, record(pick(scopes), key))
		}
		if n%2 == 0 {
			// Every fixed key carries false; its last record decides.
			parts = parts[:0]
			for range rng.Intn(6) {
				parts = append(parts, record(pick(scopes), pick(keys)))
			}
			last := "command"
			if n%4 == 2 {
				last = scopes[rng.Intn(4)]
			}
			for _, key := range fixedKeys {
				parts = append(parts, pick(scopes)+"\x00"+key+"\n"+fixedValue[key]+"\x00", last+"\x00"+key+"\n"+fixedValue[key]+"\x00")
			}
		}
		stream := strings.Join(parts, "")
		want := refRecords(stream)
		got, err := parseConfigList([]byte(stream))
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("case %d %q: got %#v err=%v, want %#v", n, stream, got, err, want)
		}
		ok := true
		for _, key := range fixedKeys {
			var last *configRecord
			for i := range want {
				if strings.EqualFold(want[i].Key, key) {
					last = &want[i]
				}
			}
			ok = ok && last != nil && last.Scope == "command" && last.HasValue && last.Value == fixedValue[key]
		}
		err = checkFixed(got, pairs)
		if (err == nil) != ok || (err != nil && !errors.Is(err, errOverrideNotHonoured)) {
			t.Fatalf("case %d %q: checkFixed = %v, want accept=%v", n, stream, err, ok)
		}
		if ok {
			accepted++
		} else {
			rejected++
		}
	}
	if accepted < 100 || rejected < 100 {
		t.Fatalf("generator is lopsided: %d accepted, %d rejected", accepted, rejected)
	}
	good := "command\x00core.fsmonitor\nfalse\x00"
	for n := range 100 {
		bad := ""
		switch n % 5 {
		case 0:
			bad = good + "local\x00a.b\n" + value() + "x"
		case 1:
			bad = good + pick(scopes) + "\x00"
		case 2:
			bad = good + pick([]string{"", "Local", "cmdline", "file:/x", "unknown"}) + "\x00a.b\nv\x00"
		case 3:
			bad = pick(scopes) + "\x00\x00" + good
		case 4:
			bad = good + pick(scopes) + "\x00\n" + value() + "\x00"
		}
		if _, err := parseConfigList([]byte(bad)); !errors.Is(err, errOverrideNotHonoured) {
			t.Fatalf("malformed case %d %q accepted: %v", n, bad, err)
		}
	}
}

func TestGitHardenEnvFilter(t *testing.T) {
	in := []string{"GIT_DIR=x", "git_work_tree=y", "GIT_CONFIG_GLOBAL=/g", "GIT_CONFIG_SYSTEM=/s", "GIT_CONFIG_NOSYSTEM=1", "PATH=/bin", "HOME=/h"}
	want := []string{"GIT_CONFIG_GLOBAL=/g", "GIT_CONFIG_SYSTEM=/s", "GIT_CONFIG_NOSYSTEM=1", "PATH=/bin", "HOME=/h"}
	if got := gitEnvFilter(slices.Clone(in)); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// assumeForeignOwner turns on git's own test switch for repo ownership.
func assumeForeignOwner(t *testing.T) {
	t.Helper()
	def := gitEnvFilter
	swapEnvFilter(t, func(env []string) []string {
		return append(slices.Clone(def(env)), "GIT_TEST_ASSUME_DIFFERENT_OWNER=1")
	})
}

func TestGitHardenHonoursOwnershipCheck(t *testing.T) {
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	var ran string
	var calls func() []string
	if isUnix() {
		repo, ran = newFsmonitorRepo(t, root)
		control(t, repo, ran, "status", "--porcelain")
		calls = fakeGit(t, root, "")
	} else {
		newRepo(t, repo)
	}
	assumeForeignOwner(t)

	_, ok, err := DiagnoseGit(repo)
	if ok || !errors.Is(err, errGitRefused) || !strings.Contains(err.Error(), "dubious ownership") {
		t.Fatalf("ok=%v err=%v, want git's ownership refusal", ok, err)
	}
	if calls != nil {
		if fired(ran) {
			t.Fatal("the monitor script ran")
		}
		if got := calls(); len(got) != 1 || !strings.HasSuffix(got[0], "rev-parse --git-dir") || strings.Contains(got[0], "--git-dir=") {
			t.Fatalf("calls = %q, want the ownership call only", got)
		}
	}
}

func TestGitHardenHonoursSafeDirectory(t *testing.T) {
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	var ran string
	if isUnix() {
		repo, ran = newFsmonitorRepo(t, root)
		control(t, repo, ran, "status", "--porcelain")
	} else {
		newRepo(t, repo)
	}
	mustWrite(t, filepath.Join(root, "home", ".gitconfig"), "[safe]\n\tdirectory = *\n", 0o644)
	assumeForeignOwner(t)

	out, ok, err := DiagnoseGit(repo)
	if !ok || !strings.Contains(out, "main") {
		t.Fatalf("ok=%v err=%v out=%q", ok, err, out)
	}
	if ran != "" && fired(ran) {
		t.Fatal("the monitor script ran")
	}
}

// A listing with none of our settings in it (an old git) stops the harvest.
func TestGitHardenRefusesEmptyListing(t *testing.T) {
	needUnix(t)
	root := gitSandbox(t)
	repo := filepath.Join(root, "repo")
	newRepo(t, repo)
	calls := fakeGit(t, root, "exit 0")
	_, ok, err := DiagnoseGit(repo)
	if ok || !errors.Is(err, errOverrideNotHonoured) {
		t.Fatalf("ok=%v err=%v, want errOverrideNotHonoured", ok, err)
	}
	if got := calls(); len(got) != 2 {
		t.Fatalf("calls = %q, want two", got)
	}
}
