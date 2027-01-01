package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMoodSource567(t *testing.T) {
	d := os.Getenv("DNF_TEST_567_BASE")
	if d == "" {
		t.Skip()
	}
	a, e := pvf.OpenScriptCache(filepath.Join(d, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	r, e := ImportMood567(a)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("moods", len(r.IDs))
	tickets, e := ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	accepted := 0
	for _, id := range []uint32{10319247, 10348588, 10348590, 10348592, 10348594, 10348596, 10348603, 10348605, 10348607, 10362470, 10400012, 10400013, 10400014, 10400015, 10400016} {
		m, e := tickets.CheckMoodTicket567(id, r, 115, "[swordman]", 1, nil, time.Now())
		s, se := tickets.StackableScript(id)
		if e == nil {
			accepted++
			if m == 0 || !r.IDs[m] || len(section(s.Cells, "[cool time]")) != 0 || len(section(s.Cells, "[cooltime group]")) != 0 {
				t.Fatal("invalid supported mood source")
			}
		}
		t.Log(id, m, e, se, section(s.Cells, "[cool time]"), section(s.Cells, "[cooltime group]"))
	}
	if accepted != 13 {
		t.Fatal(accepted)
	}
}
