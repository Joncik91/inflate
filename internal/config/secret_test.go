package config

import (
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/joho/godotenv"
)

func writeDotenv(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "inflate"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "inflate", ".env"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSecretEmptyRealEnvLosesToFile(t *testing.T) {
	writeDotenv(t, "INFLATE_T_EMPTY=fromfile\n")
	t.Setenv("INFLATE_T_EMPTY", "")
	if err := LoadDotenv(); err != nil {
		t.Fatal(err)
	}
	if got, ok := LookupSecret("INFLATE_T_EMPTY"); !ok || got != "fromfile" {
		t.Errorf("LookupSecret = %q, %v, want fromfile", got, ok)
	}
}

func TestSecretSetBeatsEnvAndFile(t *testing.T) {
	writeDotenv(t, "INFLATE_T_SET=OLD2\n")
	t.Setenv("INFLATE_T_SET", "OLD")
	if err := LoadDotenv(); err != nil {
		t.Fatal(err)
	}
	SetSecret("INFLATE_T_SET", "NEW")
	if got, _ := LookupSecret("INFLATE_T_SET"); got != "NEW" {
		t.Errorf("LookupSecret = %q, want NEW", got)
	}
}

func TestSecretConcurrentUse(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				SetSecret("INFLATE_T_RACE", "v")
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				LookupSecret("INFLATE_T_RACE")
			}
		}()
	}
	wg.Wait()
	if got, ok := LookupSecret("INFLATE_T_RACE"); !ok || got != "v" {
		t.Errorf("LookupSecret = %q, %v, want v", got, ok)
	}
}

func TestSecretGeneratedBodiesStayOutOfEnv(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	parts := []string{"# c\n", "export ", "INFLATE_G_A=", "INFLATE_G_B=", "v1", "\"q v\"", "'s v'", "\n", "\r\n", " ", "="}
	compared := 0
	for i := 0; i < 300; i++ {
		var sb strings.Builder
		for n := r.Intn(14); n > 0; n-- {
			sb.WriteString(parts[r.Intn(len(parts))])
		}
		body := sb.String()
		writeDotenv(t, body)
		path := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "inflate", ".env")
		want, readErr := godotenv.Read(path)
		before := os.Environ()
		loadErr := LoadDotenv()
		if after := os.Environ(); !slices.Equal(before, after) {
			t.Fatalf("body %q changed the environment", body)
		}
		if (readErr == nil) != (loadErr == nil) {
			t.Fatalf("body %q: LoadDotenv err %v, godotenv err %v", body, loadErr, readErr)
		}
		for k, v := range want {
			if _, set := os.LookupEnv(k); set || v == "" {
				continue
			}
			compared++
			if got, ok := LookupSecret(k); !ok || got != v {
				t.Fatalf("body %q: LookupSecret(%q) = %q, %v, want %q", body, k, got, ok, v)
			}
		}
	}
	if compared < 20 {
		t.Fatalf("generator produced only %d comparisons", compared)
	}
}
