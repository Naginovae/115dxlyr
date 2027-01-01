package quest

import (
	"dnflocal/internal/catalog"
	"os"
	"path/filepath"
	"testing"
)

func TestExpertPracticeExactCurrent567(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("actual CN catalog")
	}
	q, e := catalog.LoadQuests(filepath.Join(filepath.Dir(path), "quests.json"))
	if e != nil {
		t.Fatal(e)
	}
	enchant, disjoint := q.Quests[11009], q.Quests[10021]
	if !expertEnchantPractice567(enchant) || !expertDisjointPractice567(disjoint) {
		t.Fatal("actual source practice not recognized")
	}
	if (&Session{}).expertPractice567(enchant) || (&Session{}).expertPractice567(disjoint) {
		t.Fatal("default exposes unconfirmed wire")
	}
	s := Session{ExpertEnchant567: true}
	if !s.expertPractice567(enchant) || s.expertPractice567(disjoint) || s.expertPractice567(q.Quests[11015]) || s.expertPractice567(q.Quests[11018]) {
		t.Fatal("practice gate too broad")
	}
	s.ExpertDisjoint567 = true
	if !s.expertPractice567(disjoint) {
		t.Fatal("disjoint gate not enabled")
	}
	enchant.Prerequisites = []uint32{1}
	if s.expertPractice567(enchant) {
		t.Fatal("accepted modified prerequisite")
	}
}
