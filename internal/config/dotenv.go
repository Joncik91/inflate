package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/joho/godotenv"
)

// Secrets resolved via LookupSecret live in two in-memory maps: secrets
// holds values given to SetSecret (highest precedence) and dotenv holds
// values parsed from ~/.config/inflate/.env by LoadDotenv. Both are
// guarded by secretsMu so concurrent use is safe.
var (
	secretsMu sync.Mutex
	secrets   = make(map[string]string)
	dotenv    = make(map[string]string)
)

// dotenvPath returns the path to ~/.config/inflate/.env.
func dotenvPath() string {
	return filepath.Join(ConfigDir(), ".env")
}

// SetSecret stores a key/value pair in the in-memory secret map. A value
// given here takes precedence over both the real environment and .env.
func SetSecret(key, value string) {
	secretsMu.Lock()
	defer secretsMu.Unlock()
	secrets[key] = value
}

// LookupSecret resolves a secret by precedence: a value given to SetSecret
// first, then a non-empty real environment variable, then the .env value
// loaded by LoadDotenv. A variable that is set but empty loses to the .env
// value. Returns ("", false) when nothing is found.
func LookupSecret(key string) (string, bool) {
	secretsMu.Lock()
	defer secretsMu.Unlock()
	if v, ok := secrets[key]; ok {
		return v, true
	}
	if v, set := os.LookupEnv(key); set && v != "" {
		return v, true
	}
	if v, ok := dotenv[key]; ok {
		return v, true
	}
	return "", false
}

// LoadDotenv reads ~/.config/inflate/.env and keeps each KEY=VALUE pair in
// memory (never in the process environment), so secrets don't leak to child
// processes. A non-empty shell env var takes precedence; a variable set but
// empty loses to the .env value.
// Missing file is not an error.
func LoadDotenv() error {
	path := dotenvPath()
	parsed, err := godotenv.Read(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			return fmt.Errorf("read %s: %w", path, pathErr.Err)
		}
		// Never echo the parser's message: it can quote the offending
		// .env line, which may contain a secret value.
		return fmt.Errorf("read %s: invalid .env syntax", path)
	}
	if err := TightenPrivate(path); err != nil {
		return err
	}
	secretsMu.Lock()
	defer secretsMu.Unlock()
	dotenv = parsed
	return nil
}

// WriteEnvVar appends or replaces the line for `key` in
// ~/.config/inflate/.env. Creates the file with mode 0600.
// Preserves any other lines (including comments and blanks) untouched.
func WriteEnvVar(key, value string) error {
	if err := os.MkdirAll(ConfigDir(), 0o755); err != nil {
		return err
	}
	path := dotenvPath()

	// Read existing lines, replace the matching one if present.
	var lines []string
	matched := false
	if f, err := os.Open(path); err == nil {
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, key+"=") {
				lines = append(lines, key+"="+value)
				matched = true
			} else {
				lines = append(lines, line)
			}
		}
		f.Close()
		if err := scanner.Err(); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !matched {
		lines = append(lines, key+"="+value)
	}

	body := strings.Join(lines, "\n")
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return WritePrivate(path, []byte(body))
}
