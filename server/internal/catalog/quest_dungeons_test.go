package catalog

import (
	"slices"
	"testing"

	"dnflocal/internal/pvf"
)

func TestQuestLayerCanPrecedeItsBossRoom(t *testing.T) {
	rows := []pvf.Token{
		str("map"), num(0), num(1), num(10),
		str("layered"), num(5), num(0), num(21), num(22),
		str("boss"), num(5), num(0), num(20),
		str("layered"), num(5), num(0), num(23),
	}
	d, err := projectMaze(1, maze(t, rows), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Rooms) != 2 || len(d.Rooms[0].Layered) != 0 || d.Rooms[1].ID != 20 ||
		!slices.Equal(d.Rooms[1].Layered, []uint32{21, 22, 23}) {
		t.Fatalf("layered maps assigned out of order: %+v", d.Rooms)
	}
	rows = append(rows, str("map"), num(5), num(0), num(24))
	if _, err := projectMaze(1, maze(t, rows), false); err == nil {
		t.Fatal("accepted ambiguous layer coordinates")
	}
}

func TestQuestMonsterNPCTagKeepsSpawnBoundaries(t *testing.T) {
	first := []pvf.Token{
		tag("[monster]"), num(101), num(1), num(0), num(10), num(20), num(0), num(1), num(1),
		str("[fixed]"), str("[NPC]"),
	}
	rows := append(slices.Clone(first), num(1020), str("[boss]"),
		num(102), num(1), num(1), num(30), num(40), num(0), num(1), num(1), str("[normal]"))
	out, err := projectMonsters(Script{Cells: rows}, 69)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 || out[0].Template != 101 || out[0].Rank != 3 || out[0].Level != 69 ||
		out[1].Template != 102 || out[1].Row != 1 || out[1].Rank != 0 || out[1].Level != 70 {
		t.Fatalf("NPC tag changed monster rows: %+v", out)
	}
	for _, tail := range [][]pvf.Token{nil, {num(0)}, {num(-1)}, {str("[boss]")}} {
		if _, err := projectMonsters(Script{Cells: append(slices.Clone(first), tail...)}, 69); err == nil {
			t.Errorf("invalid NPC argument accepted: %v", tail)
		}
	}
}
