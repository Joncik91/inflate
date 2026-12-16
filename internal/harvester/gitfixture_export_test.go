package harvester

import (
	"os"
	"path/filepath"
	"testing"
)

// TestExportFixtures writes a fixture for a manual run of the built binary.
func TestExportFixtures(t *testing.T) {
	out := os.Getenv("INFLATE_FIXTURE_OUT")
	if out == "" {
		t.Skip("set INFLATE_FIXTURE_OUT to export fixtures")
	}
	out, err := filepath.Abs(out)
	if err != nil {
		t.Fatal(err)
	}
	mustMkdir(t, out)
	gitSandbox(t)
	newFsmonitorRepo(t, out)
	newFilterRepo(t, out)
	newSSHPromisorRepo(t, out)
}
