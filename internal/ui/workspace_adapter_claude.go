package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/YoanWai/agent-manager/internal/claudestats"
	"github.com/YoanWai/agent-manager/internal/store"
	uitheme "github.com/YoanWai/agent-manager/internal/ui/theme"
	"github.com/charmbracelet/lipgloss"
)

// claudeStatsDir is where the Claude Code status-line script leaves its
// copies; a test points it at a temp directory.
var claudeStatsDir = claudestats.Dir

// claudeNow is the clock the reset countdowns read.
var claudeNow = time.Now

// loadClaudeStats reads the status-line copies for the pass's sessions. It
// runs with the rest of the poll, off the update path.
func loadClaudeStats(sessions []store.Session) claudestats.Snapshot {
	ids := make([]string, 0, len(sessions))
	for _, sess := range sessions {
		if sess.AgentSessionID != "" {
			ids = append(ids, sess.AgentSessionID)
		}
	}
	return claudestats.Load(claudeStatsDir(), ids, claudeNow())
}

// claudeStatsFor is the selected or listed session's last reading.
func (m *Model) claudeStatsFor(sess store.Session) (claudestats.Stats, bool) {
	if sess.AgentSessionID == "" || m.workspace.claude.BySession == nil {
		return claudestats.Stats{}, false
	}
	stats, ok := m.workspace.claude.BySession[sess.AgentSessionID]
	return stats, ok
}

// usageColor reads a share of a budget the way a meter does: calm while
// there is room, alarming as it runs out.
func usageColor(percent float64) lipgloss.Color {
	return lipgloss.Color(uitheme.GaugeRamp(percent))
}

// headerClaudeLimits is the plan's windows for the header band:
// "claude 5h 63% ↻2h13m · 7d 12% ↻2d7h". A window whose reset has passed
// since the reading says so instead of showing a share that no longer holds.
func (m *Model) headerClaudeLimits() string {
	limits := m.workspace.claude.Limits
	if !limits.Any() {
		return ""
	}
	now := claudeNow()
	var parts []string
	for _, w := range []struct {
		label  string
		window claudestats.Window
	}{{"5h ", limits.FiveHour}, {"7d ", limits.SevenDay}} {
		if !w.window.OK {
			continue
		}
		part := uitheme.LabelStyle().Render(w.label)
		if !w.window.ResetsAt.IsZero() && !now.Before(w.window.ResetsAt) {
			parts = append(parts, part+uitheme.SubtleStyle().Render("reset"))
			continue
		}
		part += lipgloss.NewStyle().Foreground(usageColor(w.window.Percent)).Render(fmt.Sprintf("%.0f%%", w.window.Percent))
		if until := claudestats.Until(w.window.ResetsAt, now); until != "" {
			part += uitheme.SubtleStyle().Render(" ↻" + until)
		}
		parts = append(parts, part)
	}
	title := lipgloss.NewStyle().Foreground(uitheme.ColorBright()).Bold(true).Render("claude")
	return title + " " + strings.Join(parts, uitheme.SubtleStyle().Render(" · "))
}

// claudeRowContext is the short context reading a list row carries.
func (m *Model) claudeRowContext(sess store.Session) string {
	stats, ok := m.claudeStatsFor(sess)
	if !ok || !stats.HasContext {
		return ""
	}
	return fmt.Sprintf("ctx %.0f%%", stats.ContextPct)
}

// claudeDetail is the detail head's claude row: model and effort, a context
// meter with the window size, and the session's cost on the right.
func (m *Model) claudeDetail(sess store.Session) (func(room int) string, string, bool) {
	stats, ok := m.claudeStatsFor(sess)
	if !ok {
		return nil, "", false
	}
	var lead []string
	if stats.Model != "" {
		lead = append(lead, uitheme.ValueStyle().Render(stats.Model))
	}
	if stats.Effort != "" {
		lead = append(lead, uitheme.MutedStyle().Render(stats.Effort))
	}
	sep := uitheme.SubtleStyle().Render(" · ")
	value := func(room int) string {
		text := strings.Join(lead, sep)
		if !stats.HasContext {
			return text
		}
		size := ""
		if stats.ContextSize > 0 {
			size = uitheme.SubtleStyle().Render(fmt.Sprintf(" of %dk", stats.ContextSize/1000))
		}
		reading := lipgloss.NewStyle().Foreground(usageColor(stats.ContextPct)).Render(fmt.Sprintf(" %.0f%%", stats.ContextPct)) + size
		ctx := uitheme.LabelStyle().Render("ctx ")
		used := lipgloss.Width(text) + lipgloss.Width(sep) + lipgloss.Width(ctx) + lipgloss.Width(reading)
		if text == "" {
			used -= lipgloss.Width(sep)
		}
		gaugeWidth := min(10, room-used)
		if gaugeWidth >= 4 {
			ctx += uitheme.Gauge(stats.ContextPct, gaugeWidth, false, m.prefs.glyphMode)
		}
		if text == "" {
			return ctx + reading
		}
		return text + sep + ctx + reading
	}
	right := ""
	if stats.HasCost {
		right = uitheme.SubtleStyle().Render(fmt.Sprintf("$%.2f", stats.CostUSD))
	}
	return value, right, true
}
