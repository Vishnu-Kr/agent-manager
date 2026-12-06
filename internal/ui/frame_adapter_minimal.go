package ui

import (
	"strings"

	"github.com/YoanWai/agent-manager/internal/keybind"
	"github.com/YoanWai/agent-manager/internal/ui/presentation"
	uitheme "github.com/YoanWai/agent-manager/internal/ui/theme"
	"github.com/charmbracelet/x/ansi"
)

// minimalFooter is the minimal chrome's legend: one row of the few keys that
// get around, set against the right edge. The help key opens the full map.
func (m *Model) minimalFooter() legend {
	if m.focused() {
		return m.hintRow(m.focusHintPairs())
	}
	return m.hintRow(m.listHintPairs())
}

// listHintPairs are the keys a list needs: step into a session, start one,
// answer one, and the full key map.
func (m *Model) listHintPairs() [][2]string {
	var pairs [][2]string
	if m.prefs.arrowStep {
		pairs = append(pairs, [2]string{presentation.NavigationLabel(m.prefs.glyphMode, "→"), "open"})
	} else if open := m.listGlyph(keybind.Open); open != "" {
		pairs = append(pairs, [2]string{open, "open"})
	}
	for _, key := range []struct{ action, label string }{
		{keybind.Attach, "full screen"},
		{keybind.NewSession, "new"},
		{keybind.Prompt, "prompt"},
		{keybind.Help, "keys"},
	} {
		if glyph := m.listGlyph(key.action); glyph != "" {
			pairs = append(pairs, [2]string{glyph, key.label})
		}
	}
	return pairs
}

// focusHintPairs are the ways back to the list while the agent has the
// keyboard, and the review key that stays with the manager.
func (m *Model) focusHintPairs() [][2]string {
	var pairs [][2]string
	var back string
	if detach := m.services.keys.Binding(keybind.Detach).Keys(); len(detach) > 0 {
		back = detach[0].Glyph()
	}
	if m.prefs.arrowStep {
		arrow := presentation.NavigationLabel(m.prefs.glyphMode, "←")
		if back == "" {
			back = arrow
		} else {
			back = arrow + " / " + back
		}
	}
	if back != "" {
		pairs = append(pairs, [2]string{back, "back"})
	}
	if review := m.services.keys.Binding(keybind.Review).Label(); review != "" {
		pairs = append(pairs, [2]string{review, "review"})
	}
	return pairs
}

// hintRow paints pairs on one row flush with the right edge, dropping the
// leftmost pairs while the row is too narrow, and records where each key
// landed so a click presses it.
func (m *Model) hintRow(pairs [][2]string) legend {
	sep := uitheme.SubtleStyle().Render(" · ")
	room := m.layout.width - 1
	for len(pairs) > 0 {
		parts := make([]string, len(pairs))
		for i, pair := range pairs {
			parts[i] = uitheme.KeyCap(pair[0], pair[1])
		}
		text := strings.Join(parts, sep)
		width := ansi.StringWidth(text)
		if width > room {
			pairs = pairs[1:]
			continue
		}
		left := room - width
		var hits keyHits
		x := left
		for i, pair := range pairs {
			hits = hits.Add(x, x+ansi.StringWidth(pair[0]), 0, pair[0])
			x += ansi.StringWidth(parts[i]) + ansi.StringWidth(sep)
		}
		return legend{Text: strings.Repeat(" ", left) + text, Hits: hits}
	}
	return legend{Text: ""}
}
