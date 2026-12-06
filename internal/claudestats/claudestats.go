// Package claudestats reads the live numbers Claude Code hands its
// status-line command (model, effort, context use, cost, plan limits).
// Claude Code shows them to no other process, so a status-line script
// copies each session's JSON to <Dir>/<session_id>.json, and the manager
// reads those files by the conversation id it already stores per session.
package claudestats

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DirEnv overrides where the status-line script writes its copies.
const DirEnv = "CLAUDE_STATS_DIR"

// staleAfter drops copies no session has refreshed in a week: a plan's
// longest window is seven days, so anything older says nothing current.
const staleAfter = 7 * 24 * time.Hour

// Window is one plan limit: how much of it is used and when it resets.
type Window struct {
	Percent  float64
	ResetsAt time.Time
	OK       bool
}

// Limits are the account-wide plan windows. Every session of one account
// reports the same ones.
type Limits struct {
	FiveHour Window
	SevenDay Window
}

// Any reports whether either window carried a reading.
func (l Limits) Any() bool { return l.FiveHour.OK || l.SevenDay.OK }

// Stats is one Claude Code session's last status-line reading.
type Stats struct {
	Model       string
	Effort      string
	ContextPct  float64
	ContextSize int
	HasContext  bool
	CostUSD     float64
	HasCost     bool
	Limits      Limits
	UpdatedAt   time.Time
}

// Snapshot is one pass's readings: per conversation id, and the freshest
// plan limits any session reported.
type Snapshot struct {
	BySession map[string]Stats
	Limits    Limits
	LimitsAt  time.Time
}

// Dir is where the status-line script keeps its copies.
func Dir() string {
	if dir := os.Getenv(DirEnv); dir != "" {
		return dir
	}
	if dir := os.Getenv("XDG_CACHE_HOME"); dir != "" {
		return filepath.Join(dir, "claude-stats")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cache", "claude-stats")
}

// Load reads the copies for the given conversation ids, and the plan limits
// from whichever copy in dir is newest. A missing or unreadable copy is
// simply absent: the session has not answered a prompt since the script
// was installed.
func Load(dir string, ids []string, now time.Time) Snapshot {
	snap := Snapshot{BySession: map[string]Stats{}}
	if dir == "" {
		return snap
	}
	for _, id := range ids {
		if id == "" || strings.ContainsAny(id, `/\`) {
			continue
		}
		if stats, ok := readFile(filepath.Join(dir, id+".json"), now); ok {
			snap.BySession[id] = stats
		}
	}
	snap.Limits, snap.LimitsAt = newestLimits(dir, now)
	return snap
}

func newestLimits(dir string, now time.Time) (Limits, time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Limits{}, time.Time{}
	}
	type candidate struct {
		path string
		mod  time.Time
	}
	var newest []candidate
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		info, err := entry.Info()
		if err != nil || now.Sub(info.ModTime()) > staleAfter {
			continue
		}
		newest = append(newest, candidate{filepath.Join(dir, entry.Name()), info.ModTime()})
	}
	// Newest first; a session on an API key reports no limits, so the
	// search walks back to the freshest one that did.
	for len(newest) > 0 {
		best := 0
		for i := range newest {
			if newest[i].mod.After(newest[best].mod) {
				best = i
			}
		}
		if stats, ok := readFile(newest[best].path, now); ok && stats.Limits.Any() {
			return stats.Limits, stats.UpdatedAt
		}
		newest = append(newest[:best], newest[best+1:]...)
	}
	return Limits{}, time.Time{}
}

func readFile(path string, now time.Time) (Stats, bool) {
	info, err := os.Stat(path)
	if err != nil || now.Sub(info.ModTime()) > staleAfter {
		return Stats{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Stats{}, false
	}
	stats, ok := Parse(data)
	if ok {
		stats.UpdatedAt = info.ModTime()
	}
	return stats, ok
}

type statusInput struct {
	Model struct {
		DisplayName string `json:"display_name"`
		ID          string `json:"id"`
	} `json:"model"`
	Effort        json.RawMessage `json:"effort"`
	ContextWindow struct {
		UsedPercentage    *float64 `json:"used_percentage"`
		ContextWindowSize int      `json:"context_window_size"`
	} `json:"context_window"`
	Cost struct {
		TotalCostUSD *float64 `json:"total_cost_usd"`
	} `json:"cost"`
	RateLimits struct {
		FiveHour *rateWindow `json:"five_hour"`
		SevenDay *rateWindow `json:"seven_day"`
	} `json:"rate_limits"`
}

type rateWindow struct {
	UsedPercentage *float64        `json:"used_percentage"`
	ResetsAt       json.RawMessage `json:"resets_at"`
}

// Parse reads one status-line JSON document. Every field is optional:
// Claude Code leaves out what a plan or a release does not report.
func Parse(data []byte) (Stats, bool) {
	var in statusInput
	if err := json.Unmarshal(data, &in); err != nil {
		return Stats{}, false
	}
	stats := Stats{Model: in.Model.DisplayName, Effort: effortLevel(in.Effort)}
	if stats.Model == "" {
		stats.Model = in.Model.ID
	}
	if p := in.ContextWindow.UsedPercentage; p != nil {
		stats.ContextPct, stats.HasContext = *p, true
		stats.ContextSize = in.ContextWindow.ContextWindowSize
	}
	if c := in.Cost.TotalCostUSD; c != nil {
		stats.CostUSD, stats.HasCost = *c, true
	}
	stats.Limits.FiveHour = window(in.RateLimits.FiveHour)
	stats.Limits.SevenDay = window(in.RateLimits.SevenDay)
	return stats, true
}

// effortLevel accepts the effort either as a bare string or as an object
// carrying a level.
func effortLevel(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var level string
	if json.Unmarshal(raw, &level) == nil {
		return level
	}
	var obj struct {
		Level string `json:"level"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return obj.Level
	}
	return ""
}

func window(w *rateWindow) Window {
	if w == nil || w.UsedPercentage == nil {
		return Window{}
	}
	return Window{Percent: *w.UsedPercentage, ResetsAt: resetTime(w.ResetsAt), OK: true}
}

// resetTime accepts epoch seconds, as a number or a string, or an RFC 3339
// timestamp.
func resetTime(raw json.RawMessage) time.Time {
	if len(raw) == 0 {
		return time.Time{}
	}
	var seconds float64
	if json.Unmarshal(raw, &seconds) == nil && seconds > 0 {
		return time.Unix(int64(seconds), 0)
	}
	var text string
	if json.Unmarshal(raw, &text) != nil || text == "" {
		return time.Time{}
	}
	if n, err := strconv.ParseInt(text, 10, 64); err == nil && n > 0 {
		return time.Unix(n, 0)
	}
	if t, err := time.Parse(time.RFC3339, text); err == nil {
		return t
	}
	return time.Time{}
}

// Until renders the time left before t as "45m", "2h13m" or "3d4h", and
// "now" once it has passed. A zero t renders empty.
func Until(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := t.Sub(now)
	switch {
	case d <= 0:
		return "now"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m"
	case d < 24*time.Hour:
		h := int(d.Hours())
		m := int(d.Minutes()) - h*60
		return strconv.Itoa(h) + "h" + pad2(m) + "m"
	default:
		days := int(d.Hours()) / 24
		h := int(d.Hours()) - days*24
		return strconv.Itoa(days) + "d" + strconv.Itoa(h) + "h"
	}
}

func pad2(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
