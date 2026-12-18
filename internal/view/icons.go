package view

import (
	"path/filepath"
	"strings"
)

// Icon is a two-cell sign of a file's kind, drawn in its colour, like the
// file icons of WebStorm.
type Icon struct {
	Glyph string
	FG    int
}

var (
	iconText = Icon{"≡ ", RGB(0x868A91)}
	icons    = map[string]Icon{
		".ts": {"TS", RGB(0x548AF7)}, ".mts": {"TS", RGB(0x548AF7)}, ".cts": {"TS", RGB(0x548AF7)},
		".tsx": {"TS", RGB(0x548AF7)},
		".js":  {"JS", RGB(0xF2C55C)}, ".mjs": {"JS", RGB(0xF2C55C)}, ".cjs": {"JS", RGB(0xF2C55C)},
		".jsx":  {"JS", RGB(0xF2C55C)},
		".json": {"{}", RGB(0xD5B778)}, ".jsonc": {"{}", RGB(0xD5B778)},
		".md":   {"M↓", RGB(0x70AEFF)},
		".html": {"<>", RGB(0xE0855A)}, ".htm": {"<>", RGB(0xE0855A)},
		".xml": {"<>", RGB(0xD5B778)}, ".svg": {"<>", RGB(0xC77DBB)},
		".css": {"# ", RGB(0x548AF7)}, ".scss": {"# ", RGB(0xC77DBB)}, ".less": {"# ", RGB(0x548AF7)},
		".go": {"Go", RGB(0x2AACB8)},
		".py": {"Py", RGB(0xF2C55C)},
		".sh": {">_", RGB(0x6AAB73)}, ".bash": {">_", RGB(0x6AAB73)}, ".zsh": {">_", RGB(0x6AAB73)},
		".yaml": {"≡ ", RGB(0xC77DBB)}, ".yml": {"≡ ", RGB(0xC77DBB)}, ".toml": {"≡ ", RGB(0xC77DBB)},
		".env": {"$ ", RGB(0x6AAB73)},
		".png": {"▣ ", RGB(0x6AAB73)}, ".jpg": {"▣ ", RGB(0x6AAB73)}, ".jpeg": {"▣ ", RGB(0x6AAB73)},
		".gif": {"▣ ", RGB(0x6AAB73)}, ".ico": {"▣ ", RGB(0x6AAB73)}, ".webp": {"▣ ", RGB(0x6AAB73)},
	}
)

// FileIcon returns the icon of a file name.
func FileIcon(name string) Icon {
	base := strings.ToLower(filepath.Base(name))
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return icons[".env"]
	}
	if ic, ok := icons[filepath.Ext(base)]; ok {
		return ic
	}
	return iconText
}

// Render draws the icon on background bg.
func (ic Icon) Render(bg int) string {
	return Style{FG: ic.FG, BG: bg, Bold: true}.SGR() + ic.Glyph
}
