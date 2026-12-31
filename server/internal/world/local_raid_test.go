package world

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"testing"
)

// The active event controls the channel tab. It never replaces the level,
// tutorial and completed-quest checks at the destination.
func TestLocalBakalChannelRealSource(t *testing.T) {
	_, wc, table := loadStage3WorldAndTable(t)
	const bakal = 82
	rule, found := table.Admissions[bakal]
	if !found || rule.MinimumLevel == nil || *rule.MinimumLevel != 110 ||
		rule.OpenEvent == nil || *rule.OpenEvent != 641 {
		t.Fatalf("unexpected Bakal channel rule: %+v", rule)
	}
	quest, ok := table.UnlockQuest(bakal)
	if !ok || quest != 21019 {
		t.Fatalf("unexpected Bakal unlock quest: %d", quest)
	}
	original := characters.Position{Town: 38, Area: 1, X: 550, Y: 234}
	cleared := map[uint32]bool{quest: true}
	for _, tc := range []struct {
		level     byte
		graduated bool
		done      map[uint32]bool
		reason    string
	}{
		{109, true, cleared, "level_below_channel_requirement"},
		{110, false, cleared, "tutorial_incomplete"},
		{115, true, nil, "unlock_quest_incomplete"},
		{115, true, map[uint32]bool{21018: true}, "unlock_quest_incomplete"},
	} {
		if got, ok, reason := table.ProjectPosition(original, bakal, tc.level, 2, tc.graduated, tc.done); ok || reason != tc.reason || got != original {
			t.Fatalf("invalid channel admission: ok %t reason %q position %+v", ok, reason, got)
		}
	}
	dest, ok, reason := table.ProjectPosition(original, bakal, 110, 2, true, cleared)
	if !ok || reason != "" || dest != (characters.Position{Town: 152, Area: 0, X: 562, Y: 234}) {
		t.Fatalf("unexpected arrival %+v: %s", dest, reason)
	}
	s := Session{Catalog: &wc, Role: characters.Role{Level: 110}, Position: dest}
	if err := s.Validate(dest); err != nil {
		t.Fatalf("arrival is not walkable: %v", err)
	}
	room := wc.Areas[catalog.AreaKey(dest.Town, dest.Area)]
	for _, portal := range room.Portals {
		if portal.Town == dest.Town && portal.Area == 1 {
			t.Logf("Bakal type=%d event=%d unlock=%d arrival=%d/%d at %d,%d with portal to %d/1", bakal, *rule.OpenEvent, quest, dest.Town, dest.Area, dest.X, dest.Y, dest.Town)
			return
		}
	}
	t.Fatal("no static route to the Bakal waiting room")
}
