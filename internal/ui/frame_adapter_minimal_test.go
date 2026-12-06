package ui

import (
	"strings"
	"testing"

	uisettings "github.com/YoanWai/agent-manager/internal/ui/settings"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func minimalModel(t *testing.T) *Model {
	t.Helper()
	m := buildModel(t)
	m.prefs.minimalChrome = true
	return m
}

func TestMinimalChromeIsTheDefault(t *testing.T) {
	if !uisettings.FlagOn(uisettings.ChromeSetting, "") {
		t.Fatal("an unset chrome row should read as minimal")
	}
	if uisettings.FlagOn(uisettings.ChromeSetting, "full") {
		t.Fatal("full should turn the minimal chrome off")
	}
}

func TestMinimalFooterIsOneRowAgainstTheRightEdge(t *testing.T) {
	m := minimalModel(t)
	footer := m.footer()
	if rows := lipgloss.Height(footer.Text); rows != 1 {
		t.Fatalf("minimal footer = %d rows, want 1:\n%s", rows, footer.Text)
	}
	plain := ansi.Strip(footer.Text)
	if !strings.HasPrefix(plain, " ") || ansi.StringWidth(plain) != m.layout.width-1 {
		t.Fatalf("footer %q should end flush with the right edge (width %d)", plain, m.layout.width)
	}
	for _, want := range []string{"new", "prompt", "keys"} {
		if !strings.Contains(plain, want) {
			t.Errorf("footer %q is missing %q", plain, want)
		}
	}
	if len(footer.Hits) == 0 {
		t.Fatal("the footer's keys should take clicks")
	}
}

func TestMinimalFooterDropsPairsThatDoNotFit(t *testing.T) {
	m := minimalModel(t)
	m.layout.width = 14
	plain := ansi.Strip(m.footer().Text)
	if ansi.StringWidth(plain) > m.layout.width-1 {
		t.Fatalf("narrow footer %q overflows width %d", plain, m.layout.width)
	}
	if !strings.Contains(plain, "keys") {
		t.Fatalf("the key map pair should be the last one kept, got %q", plain)
	}
}

func TestMinimalHeaderKeepsOnlyTheWordmark(t *testing.T) {
	m := minimalModel(t)
	m.layout.width = 200
	seedTwoGroups(t, m)
	row := ansi.Strip(m.viewHeaderRows()[0])
	if strings.Contains(row, "agents") || strings.Contains(row, "active") || strings.Contains(row, "idle") {
		t.Fatalf("minimal header still shows fleet readings: %q", row)
	}
	m.prefs.minimalChrome = false
	if row := ansi.Strip(m.viewHeaderRows()[0]); !strings.Contains(row, "active") {
		t.Fatalf("full header lost its readings: %q", row)
	}
}

func TestMinimalChromeDropsTheDetailHead(t *testing.T) {
	m := minimalModel(t)
	seedTwoGroups(t, m)
	setRailCursor(m, 1)
	if detail := m.geometryLayout().Detail; detail != nil {
		t.Fatal("minimal chrome should reserve no rows for the detail head")
	}
	lines := m.contentLines(80, 20)
	if len(lines) == 0 || !lines[0].Rule {
		t.Fatalf("the pane's rule should open the content column, got %+v", lines[:min(len(lines), 2)])
	}
}

func TestFocusHintNamesTheWaysBack(t *testing.T) {
	m := minimalModel(t)
	m.prefs.arrowStep = true
	var labels []string
	for _, pair := range m.focusHintPairs() {
		labels = append(labels, pair[0]+" "+pair[1])
	}
	joined := strings.Join(labels, " | ")
	if !strings.HasPrefix(joined, "← / ") || !strings.Contains(joined, " back") || !strings.Contains(joined, "review") || strings.Count(joined, "back") != 1 {
		t.Fatalf("focus hint = %q", joined)
	}
}
