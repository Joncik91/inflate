//go:build linux

package output

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/Joncik91/inflate/internal/textsafe"
)

// Paste types text into the X11 window with the given ID using xdotool.
// windowID may be 0, in which case xdotool targets the focused window.
// The text is fed on stdin (`type --file -`), never as an argv element,
// so it neither appears in the process list nor can be mistaken for an
// xdotool option, and it is flattened to one line by textsafe.OneLine.
func Paste(text string, windowID int) error {
	if _, err := exec.LookPath("xdotool"); err != nil {
		return fmt.Errorf("xdotool not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	args := []string{"type", "--delay", "4"}
	if windowID > 0 {
		args = append(args, "--window", strconv.Itoa(windowID))
	}
	args = append(args, "--file", "-")
	cmd := exec.CommandContext(ctx, "xdotool", args...)
	cmd.Stdin = strings.NewReader(textsafe.OneLine(text))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("xdotool: %w (%s)", err, string(out))
	}
	return nil
}
