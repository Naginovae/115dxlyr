package pvf

import (
	"path"
	"strings"
)

// SetPermanentItems selects the inventory lifetime policy for this archive.
// Configure before importing catalogs. ReadRaw and ReadText always retain
// the original source, as do file hashes and the archive checksum.
func (a *Archive) SetPermanentItems(on bool) { a.permanentItems.Store(on) }

func (a *Archive) PermanentItems() bool { return a != nil && a.permanentItems.Load() }

func (a *Archive) itemTokens(name string, cells []Token) []Token {
	if a.PermanentItems() {
		switch strings.ToLower(path.Ext(name)) {
		case ".stk", ".equ":
			return PermanentItemTokens(cells)
		}
	}
	return cells
}

func IsItemExpiryTag(tag string) bool {
	switch tag {
	case "[expiration date]", "[usable period]", "[usable period after unsealing]",
		"[daily delete item]", "[weekly delete item]", "[fatiguetime monthly delete]",
		"[monthly delete]", "[title expiry date]", "[able expire by em]",
		"[booster result period restrict item]", "[usable datetime]":
		return true
	}
	return false
}

// PermanentItemTokens omits only item expiry fields from the projected
// tokens. Other dates, effect durations, cooldowns and package payloads
// remain intact. Never mutate a cached or shared script slice.
func PermanentItemTokens(cells []Token) []Token {
	var result []Token
	keep := 0
	for i := 0; i < len(cells); i++ {
		if cells[i].Type != 3 {
			continue
		}
		if IsItemExpiryTag(cells[i].Text) {
			if result == nil {
				result = make([]Token, 0, len(cells)-1)
			}
			result = append(result, cells[keep:i]...)
			for i+1 < len(cells) && cells[i+1].Type != 3 {
				i++
			}
			keep = i + 1
		}
	}
	if result == nil {
		return cells
	}
	return append(result, cells[keep:]...)
}
