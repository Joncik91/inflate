package harvester

import (
	"strings"
	"testing"
)

func TestVendorPrefixInsideWordIsLeftAlone(t *testing.T) {
	up := strings.Repeat("Q", 16)
	for _, in := range []string{
		"work_test_integration", "disk_test_environment", "park_test_integration",
		"task_test_runnerabcd", "ask_live_credentials",
		"MSG.NotificationSettings.defaultBehaviourName",
		"EURASIA" + up, "CABIA" + up, "MACCA" + up,
		"shelf_" + strings.Repeat("a", 34),
		"logsk_" + strings.Repeat("a", 52),
		"newhsec_" + strings.Repeat("a", 20),
		"singlpat-" + strings.Repeat("a", 24),
	} {
		if out, hits := Scrub(in); hits != 0 {
			t.Errorf("hits = %d for %q -> %q", hits, in, out)
		}
	}
}

func TestTelegramTokenNotStartingAA(t *testing.T) {
	body := "B" + strings.Repeat("A", 34)
	for _, id := range []string{"11020154", "110201543", "1102015430"} {
		out, hits := Scrub(id + ":" + body)
		if hits != 1 || strings.Contains(out, body[:8]) {
			t.Errorf("hits = %d, out = %q", hits, out)
		}
	}
}

func TestTelegramAfterBotInURL(t *testing.T) {
	body := "zz" + strings.Repeat("k", 33)
	out, hits := Scrub("https://api.example.org/bot110201543:" + body + "/getMe")
	if hits < 1 || strings.Contains(out, body[:8]) {
		t.Errorf("hits = %d, out = %q", hits, out)
	}
}
