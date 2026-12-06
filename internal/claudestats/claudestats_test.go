package claudestats

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const sample = `{
  "session_id": "abc",
  "model": {"id": "claude-sonnet-5-5", "display_name": "Sonnet 5.5"},
  "effort": {"level": "medium"},
  "context_window": {"used_percentage": 42.5, "context_window_size": 200000},
  "cost": {"total_cost_usd": 0.1234},
  "rate_limits": {
    "five_hour": {"used_percentage": 63, "resets_at": 1900000000},
    "seven_day": {"used_percentage": 12, "resets_at": "2030-01-01T00:00:00Z"}
  }
}`

func TestParseReadsEveryField(t *testing.T) {
	stats, ok := Parse([]byte(sample))
	if !ok {
		t.Fatal("Parse refused a valid document")
	}
	if stats.Model != "Sonnet 5.5" || stats.Effort != "medium" {
		t.Fatalf("model/effort = %q/%q", stats.Model, stats.Effort)
	}
	if !stats.HasContext || stats.ContextPct != 42.5 || stats.ContextSize != 200000 {
		t.Fatalf("context = %+v", stats)
	}
	if !stats.HasCost || stats.CostUSD != 0.1234 {
		t.Fatalf("cost = %+v", stats)
	}
	if !stats.Limits.FiveHour.OK || stats.Limits.FiveHour.ResetsAt.Unix() != 1900000000 {
		t.Fatalf("five hour = %+v", stats.Limits.FiveHour)
	}
	if want := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC); !stats.Limits.SevenDay.ResetsAt.Equal(want) {
		t.Fatalf("seven day reset = %v, want %v", stats.Limits.SevenDay.ResetsAt, want)
	}
}

func TestParseToleratesMissingFields(t *testing.T) {
	stats, ok := Parse([]byte(`{"model":{"display_name":"Opus"},"effort":"high"}`))
	if !ok || stats.Model != "Opus" || stats.Effort != "high" || stats.HasContext || stats.HasCost || stats.Limits.Any() {
		t.Fatalf("sparse document = %+v, %v", stats, ok)
	}
	if _, ok := Parse([]byte("not json")); ok {
		t.Fatal("Parse accepted garbage")
	}
}

func TestLoadReadsSessionsAndNewestLimits(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(name, body string, age time.Duration) {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	write("old.json", `{"rate_limits":{"five_hour":{"used_percentage":10}}}`, time.Hour)
	write("abc.json", sample, time.Minute)
	write("nolimits.json", `{"model":{"display_name":"API"}}`, time.Second)
	write("stale.json", `{"rate_limits":{"five_hour":{"used_percentage":99}}}`, 8*24*time.Hour)

	snap := Load(dir, []string{"abc", "missing", "../escape"}, now)
	if _, ok := snap.BySession["abc"]; !ok || len(snap.BySession) != 1 {
		t.Fatalf("sessions = %+v", snap.BySession)
	}
	if snap.Limits.FiveHour.Percent != 63 {
		t.Fatalf("limits came from the wrong copy: %+v", snap.Limits)
	}
}

func TestUntil(t *testing.T) {
	now := time.Unix(1000000, 0)
	cases := map[time.Duration]string{
		-time.Minute:                 "now",
		45 * time.Minute:             "45m",
		2*time.Hour + 13*time.Minute: "2h13m",
		2*time.Hour + 5*time.Minute:  "2h05m",
		3*24*time.Hour + 4*time.Hour: "3d4h",
	}
	for d, want := range cases {
		if got := Until(now.Add(d), now); got != want {
			t.Errorf("Until(+%v) = %q, want %q", d, got, want)
		}
	}
	if Until(time.Time{}, now) != "" {
		t.Error("zero time should render empty")
	}
}
