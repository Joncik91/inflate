package tui

import (
	"strings"
	"testing"

	"github.com/Joncik91/inflate/internal/config"
	"github.com/Joncik91/inflate/internal/harvester"
)

type escapedNameProvider struct{ stubProvider }

func (escapedNameProvider) Name() string { return "ollama:m\x1b]0;t\x07" }

func newSanitiseModel(t *testing.T) Model {
	t.Helper()
	h, err := harvester.New(harvester.Options{ProjectDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	m := New(stubProvider{}, h, config.Config{}, 0)
	m.inflightID = 1
	return m
}

func feed(m Model, texts ...string) Model {
	for _, s := range texts {
		next, _ := m.Update(inflateChunkMsg{Text: s, ReqID: 1})
		m = next.(Model)
	}
	return m
}

func done(m Model) Model {
	next, _ := m.Update(inflateDoneMsg{ReqID: 1})
	return next.(Model)
}

func TestChunkTextIsCleanedForPreview(t *testing.T) {
	m := feed(newSanitiseModel(t), "ok\x1b[2J")
	if m.preview != "ok[2J" {
		t.Errorf("preview = %q", m.preview)
	}
}

func TestRuneSplitAcrossChunksSurvives(t *testing.T) {
	m := done(feed(newSanitiseModel(t), "\xc3", "\xa9", "\xe2", "\x82\xac"))
	if m.preview != "é€" {
		t.Errorf("preview = %q", m.preview)
	}
}

func TestDanglingByteIsFlushedOnDone(t *testing.T) {
	m := done(feed(newSanitiseModel(t), "a\xc3"))
	if m.preview != "a�" {
		t.Errorf("preview = %q", m.preview)
	}
}

func TestDanglingByteIsFlushedOnFailure(t *testing.T) {
	m := feed(newSanitiseModel(t), "a\xc3")
	next, _ := m.Update(inflateFailMsg{ReqID: 1, Err: "boom"})
	if got := next.(Model).preview; got != "a�" {
		t.Errorf("preview = %q", got)
	}
}

func TestStatusLineCleansNeighborNames(t *testing.T) {
	m := newSanitiseModel(t)
	m.bundle.NeighborRepos = []string{"evil\x1b]0;t\x07"}
	m.bundle.GitOK = false
	out := renderStatus(m)
	if !strings.Contains(out, "evil") || strings.Contains(out, "\x1b]") || strings.Contains(out, "\x07") {
		t.Errorf("status = %q", out)
	}
}

func TestStatusLineCleansProviderName(t *testing.T) {
	m := newSanitiseModel(t)
	m.provider = escapedNameProvider{}
	out := renderStatus(m)
	if !strings.Contains(out, "ollama:m") || strings.Contains(out, "\x1b]") || strings.Contains(out, "\x07") {
		t.Errorf("status = %q", out)
	}
}

func TestErrorBannerIsCleaned(t *testing.T) {
	next, _ := newSanitiseModel(t).Update(inflateFailMsg{ReqID: 1, Err: "\x1b[31mboom"})
	banner := next.(Model).errBanner
	if !strings.Contains(banner, "boom") || strings.Contains(banner, "\x1b") {
		t.Errorf("banner = %q", banner)
	}
}
