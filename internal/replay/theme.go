package replay

import (
	"fmt"
	"math/bits"
)

type Theme struct {
	Key      string
	Board    string
	Empty    string
	HudFg    string
	HudMuted string
	HudLine  string
	Dark     bool
	Tiles    []string
}

var Themes = []Theme{
	{
		Key:      "adwaita",
		Board:    "#deddda",
		Empty:    "#f6f5f4",
		HudFg:    "#2e2a26",
		HudMuted: "#655e57",
		HudLine:  "rgba(46, 42, 38, 0.28)",
		Dark:     false,
		Tiles: []string{
			"#ff7800", "#33d17a", "#3584e4", "#f6d32d", "#9141ac", "#b5835a",
			"#e01b24", "#c64600", "#26a269", "#1a5fb4", "#e5a50a",
		},
	},
	{
		Key:      "tango",
		Board:    "#babdb6",
		Empty:    "#ffffff",
		HudFg:    "#20221f",
		HudMuted: "#4b4f49",
		HudLine:  "rgba(32, 34, 31, 0.3)",
		Dark:     false,
		Tiles: []string{
			"#fce94f", "#8ae234", "#fcaf3e", "#729fcf", "#ad7fa8", "#c17d11",
			"#ef2929", "#c4a000", "#4e9a06", "#ce5c00", "#204a87",
		},
	},
	{
		Key:      "classic",
		Board:    "#756452",
		Empty:    "#baac9a",
		HudFg:    "#f9f6f2",
		HudMuted: "#d8cbbb",
		HudLine:  "rgba(249, 246, 242, 0.36)",
		Dark:     true,
		Tiles: []string{
			"#eee4da", "#ede0c8", "#f2b179", "#f59563", "#f67c5f", "#f65e3b",
			"#edcf72", "#edcc61", "#edc850", "#edc53f", "#edc22e", "#3c3a32",
		},
	},
}

func ThemeByName(name string) (Theme, bool) {
	for _, t := range Themes {
		if t.Key == name {
			return t, true
		}
	}
	return Theme{}, false
}

func (t Theme) TileColors(value uint64) (string, string) {
	if value < 2 {
		return t.Empty, t.HudFg
	}
	exp := bits.Len64(value) - 1
	if exp < 1 {
		exp = 1
	}

	switch t.Key {
	case "tango":
		idx := (exp - 1) % len(t.Tiles)
		bg := t.Tiles[idx]
		if exp > len(t.Tiles) {
			shift := 1
			switch exp % 3 {
			case 1:
				shift = 2
			case 2:
				shift = 4
			}
			bg = shiftHex(bg, shift)
		}
		return bg, "#ffffff"
	case "classic":
		idx := exp - 1
		if idx >= len(t.Tiles) {
			idx = len(t.Tiles) - 1
		}
		fg := "#f9f6f2"
		if exp <= 2 {
			fg = "#776e65"
		}
		return t.Tiles[idx], fg
	default:
		idx := exp - 1
		if idx >= len(t.Tiles) {
			idx = len(t.Tiles) - 1
		}
		return t.Tiles[idx], "#ffffff"
	}
}

func shiftHex(hex string, shift int) string {
	var r, g, b int
	_, _ = fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b)
	return fmt.Sprintf("#%02x%02x%02x", (r<<shift)&255, (g<<shift)&255, (b<<shift)&255)
}
