package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"testing"
)

func TestEmblemBoardFame567OwnAndPlatinumTopTwo(t *testing.T) {
	var board EmblemBoard567
	board[0][0] = 1
	board[4][0] = 2
	board[5][0] = 3
	board[5][1] = 4
	board[6][0] = 5
	board[6][1] = 6
	board[1][0] = 7 // wrong target, not counted
	lookup := func(id uint32) (catalog.Item, bool) {
		target := "[A socket]"
		if id >= 3 && id <= 6 {
			target = "[S socket]"
		}
		return catalog.Item{ID: id, Kind: "[avatar emblem]", Stackable: true, Source: catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[avatar emblem target type]"}, {Type: 6, Text: target}, {Type: 3, Text: "[/avatar emblem target type]"}}}}, true
	}
	got, missing := EmblemBoardFame567(board, lookup, func(it catalog.Item) (uint32, error) { return it.ID * 10, nil })
	if got != 140 || len(missing) != 1 || missing[0] != 7 {
		t.Fatal(got, missing)
	}
}
