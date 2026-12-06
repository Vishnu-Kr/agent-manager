package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/YoanWai/agent-manager/internal/claudestats"
	"github.com/YoanWai/agent-manager/internal/store"
	"github.com/charmbracelet/x/ansi"
)

func fixClaudeClock(t *testing.T, now time.Time) {
	t.Helper()
	previous := claudeNow
	claudeNow = func() time.Time { return now }
	t.Cleanup(func() { claudeNow = previous })
}

func TestHeaderShowsClaudeLimitsWithResets(t *testing.T) {
	now := time.Unix(2000000000, 0)
	fixClaudeClock(t, now)
	m := &Model{}
	if got := m.headerClaudeLimits(); got != "" {
		t.Fatalf("no readings should show nothing, got %q", got)
	}
	m.workspace.claude.Limits = claudestats.Limits{
		FiveHour: claudestats.Window{Percent: 63, ResetsAt: now.Add(2*time.Hour + 13*time.Minute), OK: true},
		SevenDay: claudestats.Window{Percent: 12, ResetsAt: now.Add(-time.Minute), OK: true},
	}
	if got, want := ansi.Strip(m.headerClaudeLimits()), "claude 5h 63% ↻2h13m · 7d reset"; got != want {
		t.Fatalf("header = %q, want %q", got, want)
	}
}

func TestHeaderAgentsKeepsLimitsWithoutRunningAgents(t *testing.T) {
	fixClaudeClock(t, time.Unix(2000000000, 0))
	m := &Model{}
	m.workspace.claude.Limits.FiveHour = claudestats.Window{Percent: 5, OK: true}
	if got := ansi.Strip(m.headerAgents()); got != "claude 5h 5%" {
		t.Fatalf("header agents = %q", got)
	}
	m.workspace.agents = agentStats{count: 1, cpu: 3, ram: 1, rss: 1 << 20}
	if got := ansi.Strip(m.headerAgents()); !strings.HasPrefix(got, "claude 5h 5%   agents total usage:") {
		t.Fatalf("header agents with a fleet = %q", got)
	}
}

func TestClaudeRowAndDetailReadTheSessionsCopy(t *testing.T) {
	m := &Model{}
	sess := store.Session{AgentSessionID: "abc"}
	if m.claudeRowContext(sess) != "" {
		t.Fatal("a session without a reading should carry no context")
	}
	if _, _, ok := m.claudeDetail(sess); ok {
		t.Fatal("a session without a reading should have no claude row")
	}
	m.workspace.claude.BySession = map[string]claudestats.Stats{"abc": {
		Model: "Sonnet 5.5", Effort: "medium", ContextPct: 42, ContextSize: 200000, HasContext: true, CostUSD: 0.5, HasCost: true,
	}}
	if got := m.claudeRowContext(sess); got != "ctx 42%" {
		t.Fatalf("row context = %q", got)
	}
	value, cost, ok := m.claudeDetail(sess)
	if !ok || ansi.Strip(cost) != "$0.50" {
		t.Fatalf("detail cost = %q, %v", cost, ok)
	}
	got := ansi.Strip(value(80))
	for _, part := range []string{"Sonnet 5.5", "medium", "ctx ", "42%", "of 200k"} {
		if !strings.Contains(got, part) {
			t.Errorf("detail %q is missing %q", got, part)
		}
	}
	if narrow := ansi.Strip(value(20)); strings.ContainsAny(narrow, "━─╸") {
		t.Errorf("a narrow column should drop the meter, got %q", narrow)
	}
}

func TestLoadClaudeStatsReadsTheSessionsByConversation(t *testing.T) {
	dir := t.TempDir()
	previous := claudeStatsDir
	claudeStatsDir = func() string { return dir }
	t.Cleanup(func() { claudeStatsDir = previous })
	fixClaudeClock(t, time.Now())
	body := `{"model":{"display_name":"Opus"},"context_window":{"used_percentage":7}}`
	if err := os.WriteFile(filepath.Join(dir, "conv-1.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	snap := loadClaudeStats([]store.Session{{AgentSessionID: "conv-1"}, {AgentSessionID: ""}, {AgentSessionID: "conv-2"}})
	if stats, ok := snap.BySession["conv-1"]; !ok || stats.ContextPct != 7 || len(snap.BySession) != 1 {
		t.Fatalf("loaded = %+v", snap.BySession)
	}
}
