package harvester

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Joncik91/inflate/internal/config"
)

// Every secret-looking value is built at run time.
var (
	cliPW  = "S3cret" + "PW9x"
	cliPW2 = "Qz7mt" + "Lp4k"
	cliPW3 = "Vn2hc" + "Ry8d"
	cliUP  = "admin:" + cliPW
	cliUQ  = "user:" + `"P W"`
)

type cliCase struct {
	in, want string
	hits     int
}

const red = "[REDACTED]"

func checkCLI(t *testing.T, cases []cliCase) {
	t.Helper()
	for _, c := range cases {
		got, n := Scrub(c.in)
		if got != c.want || n != c.hits {
			t.Errorf("Scrub(%q) = %q, %d; want %q, %d", c.in, got, n, c.want, c.hits)
		}
	}
}

// one replaces each value in line by the placeholder.
func one(line string, values ...string) cliCase {
	want := line
	for _, v := range values {
		want = strings.Replace(want, v, red, 1)
	}
	return cliCase{line, want, len(values)}
}

func same(line string) cliCase { return cliCase{line, line, 0} }

// 8.1
func cliCurlCases() []cliCase {
	header := "curl -H 'Content-Type: a; b' \"https://h/?a=1&b=2\" -u "
	return []cliCase{
		one("curl -u "+cliUP+" https://h/x", cliUP),
		one("curl --user "+cliUP+" https://h/x", cliUP),
		one("curl -s https://h/x -u "+cliUP, cliUP),
		one("curl -u"+cliUP+" https://h", cliUP),
		one("curl --user="+cliUP+" https://h", cliUP),
		one("curl -u "+cliUQ, cliUQ),
		one(header+cliUP, cliUP),
		one("curl -sku "+cliUP+" https://h", cliUP),
		one("curl -fsSu "+cliUP+" https://h", cliUP),
		one("curl -su "+cliUP, cliUP),
		one("curl -su"+cliUP+" https://h", cliUP),
		one("curl -uku "+cliUP+" https://h", cliUP),
		one("curl -o out -su "+cliUP, cliUP),
	}
}

// 8.2
func cliMySQLCases() []cliCase {
	return []cliCase{
		one("mysql -uroot -p"+cliPW+" db", cliPW),
		one("mariadb -h x -u r -p'P W' db", "'P W'"),
	}
}

// 8.3
func cliLoginCases() []cliCase {
	return []cliCase{
		one("sshpass -p "+cliPW+" ssh host", cliPW),
		one("docker login -p "+cliPW, cliPW),
		one("docker login -u me -p "+cliPW+" reg.io", cliPW),
		one("docker login --password "+cliPW+" reg", cliPW),
	}
}

// 8.4
func cliGenericCases() []cliCase {
	return []cliCase{
		one("app --password "+cliPW, cliPW),
		one("app --token "+cliPW, cliPW),
		one("app --passwd "+cliPW+" --api-key "+cliPW2+" --secret "+cliPW3, cliPW, cliPW2, cliPW3),
		one("app --token "+cliPW+"\r\n", cliPW),
		{"app --token abc\\\r\n", "app --token " + red + "\\\r\n", 1},
		{"app --token abc\\\n", "app --token " + red + "\\\n", 1},
	}
}

// 8.4b
func cliQuotedCases() []cliCase {
	return []cliCase{
		{`app --password "hello world"`, "app --password " + red, 1},
		{`app --password 'hello world'`, "app --password " + red, 1},
		{`sshpass -p "a b\" c" ssh h`, "sshpass -p " + red + " ssh h", 1},
		{`app --password "unterminated tail`, "app --password " + red, 1},
		{`app --token "a b"x`, "app --token " + red, 1},
		{`app --password a\ b c`, "app --password " + red + " c", 1},
		{`app --token ab"cd`, "app --token " + red + `"cd`, 1},
		{"app --password \"a\\\r\n", "app --password " + red + "\\\r\n", 1},
	}
}

// 8.5
func cliGuardCases() []cliCase {
	var out []cliCase
	for _, l := range []string{
		"mkdir -p build/out", "ssh -p 22 host", "scp -P 22 a b", "app --token-file x",
		"docker login --password-stdin", "cp -p a b", "mysql -p", "mysql -p db",
		"mysql db && cp -pr a b", "curl -u", "curl -u me https://h", "docker login -u me",
		"docker run -p 80:80 img", "app --token -v", "curl -sk https://h -o a:b",
		"curl --url https://h/a:b",
	} {
		out = append(out, same(l))
	}
	return out
}

// 8.5b
func cliPairingCases() []cliCase {
	return []cliCase{
		one("app --password --token "+cliPW, cliPW),
		one("sshpass -p "+cliPW+" ssh -p 22 host", cliPW),
	}
}

// 8.8
func cliNeighbourCases() []cliCase {
	akia := "AKIA" + "ABCDEFGH23456789"
	gh := "gh" + "p_" + strings.Repeat("A", 24)
	return []cliCase{
		{akia + "mysql -p" + cliPW, red + "mysql -p" + cliPW, 1},
		{"curl" + gh + " -u a:b", "curl" + red + " -u a:b", 1},
		{`mysql -e 'password="a;b"' -p` + cliPW + " db", `mysql -e 'password="` + red + `"' -p` + cliPW + " db", 1},
		{"curl -u abcBearer xyz:q", "curl -u abc" + red + ":q", 1},
		{`app --token Bearer abc"d"`, "app --token " + red + `"d"`, 1},
	}
}

func TestScrubCLICurl(t *testing.T)      { checkCLI(t, cliCurlCases()) }
func TestScrubCLIMySQL(t *testing.T)     { checkCLI(t, cliMySQLCases()) }
func TestScrubCLILogin(t *testing.T)     { checkCLI(t, cliLoginCases()) }
func TestScrubCLIGeneric(t *testing.T)   { checkCLI(t, cliGenericCases()) }
func TestScrubCLIQuoted(t *testing.T)    { checkCLI(t, cliQuotedCases()) }
func TestScrubCLIGuards(t *testing.T)    { checkCLI(t, cliGuardCases()) }
func TestScrubCLIPairing(t *testing.T)   { checkCLI(t, cliPairingCases()) }
func TestScrubCLINeighbour(t *testing.T) { checkCLI(t, cliNeighbourCases()) }

// 8.6
func TestScrubCLILinear(t *testing.T) {
	if testing.Short() {
		t.Skip("timing")
	}
	inputs := []struct {
		name string
		gen  func(n int) string
		hits func(n int) int
	}{
		{"flags only", func(n int) string { return strings.Repeat("--password ", n) }, func(int) int { return 0 }},
		{"one line", func(n int) string { return "x" + strings.Repeat(" --token v", n) }, func(n int) int { return n }},
		{"curl lines", func(n int) string { return strings.Repeat("curl -s -u a:b https://h\n", n) }, func(n int) int { return n }},
		{"curl words", func(n int) string { return strings.Repeat("curl ", n) }, func(int) int { return 0 }},
		{"mysql words", func(n int) string { return strings.Repeat("mysql -pX ", n) }, func(n int) int { return n }},
	}
	for _, c := range inputs {
		best := func(n int) time.Duration {
			in := c.gen(n)
			var min time.Duration
			for i := range 3 {
				start := time.Now()
				_, hits := Scrub(in)
				d := time.Since(start)
				if hits != c.hits(n) {
					t.Fatalf("%s n=%d: hits %d, want %d", c.name, n, hits, c.hits(n))
				}
				if i == 0 || d < min {
					min = d
				}
			}
			return min
		}
		small, large := best(5000), best(20000)
		if large >= 8*small {
			t.Errorf("%s: %v at 5000, %v at 20000", c.name, small, large)
		}
	}
}

// ---- reference reading of one shell line, independent of the rules' regexps.

type cliTok struct{ start, end int }

func cliWords(s string) []cliTok {
	var out []cliTok
	i := 0
	for i < len(s) {
		if s[i] == ' ' || s[i] == '\t' {
			i++
			continue
		}
		start := i
	word:
		for i < len(s) && s[i] != ' ' && s[i] != '\t' {
			switch s[i] {
			case '"', '\'':
				q, j, closed := s[i], i+1, false
				for ; j < len(s); j++ {
					if q == '"' && s[j] == '\\' && j+1 < len(s) {
						j++
						continue
					}
					if s[j] == q {
						closed = true
						break
					}
				}
				switch {
				case closed:
					i = j + 1
				case i == start:
					i = len(s)
				default:
					break word
				}
			case '\\':
				if i+1 < len(s) {
					i += 2
				} else {
					break word
				}
			default:
				i++
			}
		}
		out = append(out, cliTok{start, i})
		for i < len(s) && s[i] != ' ' && s[i] != '\t' {
			i++
		}
	}
	return out
}

func cliAlnum(s string) bool {
	for i := range len(s) {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// cliSlots returns the byte ranges of line that hold a secret.
func cliSlots(line string) []cliTok {
	words := cliWords(line)
	text := func(i int) string { return line[words[i].start:words[i].end] }
	slots := map[int]cliTok{}
	add := func(t cliTok) { slots[t.start] = t }
	for i := range words {
		switch text(i) {
		case "--password", "--passwd", "--token", "--api-key", "--secret":
			if i+1 < len(words) && !strings.HasPrefix(text(i+1), "-") {
				add(words[i+1])
			}
		}
	}
	for c := range words {
		switch cmd := text(c); {
		case cmd == "curl":
			for i := c + 1; i < len(words); i++ {
				w := text(i)
				var v cliTok
				found := false
				switch {
				case w == "--user" || (len(w) > 1 && w[0] == '-' && cliAlnum(w[1:]) && strings.HasSuffix(w, "u")):
					if i+1 < len(words) {
						v, found = words[i+1], true
					}
				case strings.HasPrefix(w, "--user="):
					v, found = cliTok{words[i].start + len("--user="), words[i].end}, len(w) > len("--user=")
				case len(w) > 2 && w[0] == '-':
					u := strings.IndexByte(w[1:], 'u')
					if u >= 0 && cliAlnum(w[1:1+u]) && len(w) > u+2 {
						v, found = cliTok{words[i].start + u + 2, words[i].end}, true
					}
				}
				if found {
					if strings.Contains(line[v.start:v.end], ":") {
						add(v)
					}
					break
				}
			}
		case cmd == "mysql" || cmd == "mariadb":
			for i := c + 1; i < len(words); i++ {
				if w := text(i); strings.HasPrefix(w, "-p") && len(w) > 2 {
					add(cliTok{words[i].start + 2, words[i].end})
					break
				}
			}
		case cmd == "sshpass" || (cmd == "login" && c > 0 && text(c-1) == "docker"):
			for i := c + 1; i < len(words); i++ {
				if text(i) == "-p" {
					if i+1 < len(words) {
						add(words[i+1])
					}
					break
				}
			}
		}
	}
	var out []cliTok
	for i := range len(line) {
		if t, ok := slots[i]; ok {
			out = append(out, t)
		}
	}
	return out
}

// cliCorpus is the slice's input space: 400 single lines.
func cliCorpus() []string {
	rng := rand.New(rand.NewSource(8))
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#%"
	pick := func(l []string) string { return l[rng.Intn(len(l))] }
	raw := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = chars[rng.Intn(len(chars))]
		}
		return string(b)
	}
	value := func() string {
		v := raw(6 + rng.Intn(15))
		if rng.Intn(10) >= 3 {
			return v
		}
		if rng.Intn(2) == 0 {
			return "'" + v + "'"
		}
		if rng.Intn(2) == 0 {
			return `"` + v[:3] + ` \"` + v[3:] + `"`
		}
		return `"` + v + `"`
	}
	cluster := func() string {
		b := make([]byte, 1+rng.Intn(3))
		for i := range b {
			b[i] = "sfkSLvu"[rng.Intn(7)]
		}
		return string(b)
	}
	user := func() string { return "user:" + value() }
	item := func() string {
		switch rng.Intn(15) {
		case 0:
			return "-u " + user()
		case 1:
			return "--user u:" + value()
		case 2:
			return "-" + cluster() + "u " + user()
		case 3:
			return "-" + cluster() + "u" + user()
		case 4:
			return "-p" + value()
		case 5:
			return "-p " + value()
		case 6:
			return pick([]string{"--password", "--passwd", "--token", "--api-key", "--secret"}) + " " + value()
		case 7:
			return "--token -v"
		case 8:
			return "--token-file f"
		case 9:
			return "--password-stdin"
		case 10:
			return "-P 22"
		case 11:
			return "host"
		default:
			return "-v"
		}
	}
	var out []string
	for range 400 {
		line := pick([]string{"", "", "sudo ", "LANG=C "}) +
			pick([]string{"curl", "mysql", "mariadb", "sshpass", "docker login", "app", "mkdir", "ssh", "scp", "cp"})
		for range 1 + rng.Intn(4) {
			line += " " + item()
		}
		out = append(out, line)
	}
	return out
}

func TestScrubCLIGenerated(t *testing.T) {
	secrets := 0
	for n, line := range cliCorpus() {
		var want strings.Builder
		pos := 0
		slots := cliSlots(line)
		for _, s := range slots {
			want.WriteString(line[pos:s.start])
			want.WriteString(red)
			pos = s.end
		}
		want.WriteString(line[pos:])
		secrets += len(slots)
		got, hits := Scrub(line)
		if got != want.String() || hits != len(slots) {
			t.Fatalf("case %d %q: got %q, %d; want %q, %d", n, line, got, hits, want.String(), len(slots))
		}
	}
	if secrets < 100 {
		t.Fatalf("generator is too thin: %d secrets", secrets)
	}
}

// 8.7
func TestScrubCLIIdempotent(t *testing.T) {
	var inputs []string
	for _, set := range [][]cliCase{cliCurlCases(), cliMySQLCases(), cliLoginCases(), cliGenericCases(),
		cliQuotedCases(), cliGuardCases(), cliPairingCases(), cliNeighbourCases()} {
		for _, c := range set {
			inputs = append(inputs, c.in)
		}
	}
	inputs = append(inputs, cliCorpus()...)
	inputs = append(inputs, "--password="+cliPW, "--token="+cliPW)
	for _, x := range inputs {
		out, _ := Scrub(x)
		if again, n := Scrub(out); n != 0 || again != out {
			t.Fatalf("Scrub(%q) = %q; second pass %q, %d", x, out, again, n)
		}
	}
	placeholders := []cliCase{same("app --token " + red), same("mysql -p" + red), same("curl -u " + red + " https://h")}
	checkCLI(t, placeholders)
	for _, x := range inputs[:1] {
		if out, n := Scrub(x); n == 0 || out == x {
			t.Fatalf("nothing redacted in %q", x)
		}
	}
}

// 8.10: the path the terminal UI takes.
func TestScrubCLIHarvest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	history := filepath.Join(home, "history")
	a, b, c := "Hs"+"7wq2Lm", "Jd"+"4kp9Rt", "Mx"+"8vb3 Nc"
	lines := "sshpass -p " + a + " ssh host\nmysql -uroot -p" + b + " db\napp --token '" + c + "'\nssh -p 22 host\n"
	if err := os.WriteFile(history, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HISTFILE", history)
	dir := filepath.Join(home, "project")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	h, err := New(Options{
		ProjectDir:         dir,
		ClaudeProjectsRoot: filepath.Join(home, "claude-projects"),
		ClaudeSessionsDir:  filepath.Join(home, "claude-sessions"),
		Profile:            config.Profile{},
	})
	if err != nil {
		t.Fatal(err)
	}
	h.collectOnce()
	bundle := h.Latest()
	for _, secret := range []string{a, b, c} {
		if strings.Contains(bundle.Shell, secret) {
			t.Errorf("shell section still holds a value: %q", bundle.Shell)
		}
	}
	if !strings.Contains(bundle.Shell, "ssh -p 22 host") {
		t.Errorf("shell section lost a plain line: %q", bundle.Shell)
	}
	if bundle.Redacted != 3 {
		t.Errorf("Redacted = %d, want 3", bundle.Redacted)
	}
}
