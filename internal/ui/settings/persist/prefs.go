package persist

import uisettings "github.com/YoanWai/agent-manager/internal/ui/settings"

// StoredTerminalBackground reads the background row. Anything but an
// explicit "theme", a store error included, keeps the terminal's own
// colors, so a translucent terminal stays translucent by default.
func StoredTerminalBackground(reader Reader) (bool, error) {
	chosen, err := reader.Setting(uisettings.BackgroundSetting)
	return chosen != "theme", err
}

// StoredSplitLayout reads the review layout row; anything but "unified"
// keeps the split.
func StoredSplitLayout(reader Reader) (bool, error) {
	chosen, err := reader.Setting(uisettings.DiffLayoutSetting)
	return chosen != "unified", err
}
