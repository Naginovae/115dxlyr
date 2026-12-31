package catalog

import (
	"fmt"
	"strings"

	"dnflocal/internal/pvf"
)

func (j *MichaelaJudgment) readDungeons(a *pvf.Archive, t judgmentRows) error {
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return err
	}
	j.Dungeons = map[uint32]Dungeon{}
	j.RetrySeconds = map[uint32]uint32{}
	j.RetryGroups = map[uint32]uint32{}
	bosses := map[uint32]uint32{}
	for _, r := range t.rows(t.one(t.one(-1, "[PHASE]").Index, "[DUNGEONS]").Index, "[DUNGEON INFO]") {
		id := t.number(r.Index, "[INDEX]")
		if _, duplicate := j.RetrySeconds[id]; id == 0 || duplicate {
			return fmt.Errorf("invalid judgment dungeon index %d", id)
		}
		j.RetrySeconds[id] = t.number(r.Index, "[MEMBER RETRY TIME]")
		j.RetryGroups[id] = t.number(r.Index, "[RETRY TIME GROUP]")
		kind := t.text(r.Index, "[TYPE]")
		want := "michaela raid object"
		switch kind {
		case "home", "field":
			if kind == "home" && id != j.Home || kind == "field" && id != j.Field {
				return fmt.Errorf("conflicting heroes %s", kind)
			}
			want = "michaela raid " + kind
		case "boss":
			if idx.dungeons[id] == "" {
				// The source declares two unused retry rows without scripts.
				// A missing object target is still fatal below.
				j.Unindexed = append(j.Unindexed, id)
				continue
			}
		default:
			return fmt.Errorf("invalid heroes dungeon type %q", kind)
		}
		d, err := idx.combatDungeon(id, want, j.MinimumFame)
		if err != nil {
			return fmt.Errorf("judgment dungeon %d: %w", id, err)
		}
		if !hasSection(d.Source.Cells, "[disable drop item]") {
			return fmt.Errorf("unexpected drops in heroes dungeon %d", id)
		}
		d.ExcludeGoldDrop = true
		hunt := section(d.Source.Cells, "[hunt boss]")
		if len(hunt) != 2 || hunt[0].Type != 0 || hunt[0].Value <= 0 || hunt[1].Type != 0 || hunt[1].Value != 1 {
			return fmt.Errorf("invalid heroes boss rule %d", id)
		}
		bosses[id] = uint32(hunt[0].Value)
		if kind == "boss" {
			balance := section(d.Source.Cells, "[dungeon balance table by raid difficulty]")
			// The closing scene has no combat override.
			if id != j.Objects["5P_LAST_SHOW"].Dungeon && (len(balance) <= judgmentBalanceIndex || !strings.EqualFold(strings.ReplaceAll(balance[judgmentBalanceIndex].Text, "\\", "/"), judgmentBalance)) {
				return fmt.Errorf("missing heroes balance selector for %d", id)
			}
		}
		if err := loadJudgmentRooms(idx, &d, kind, bosses[id]); err != nil {
			return fmt.Errorf("judgment dungeon %d: %w", id, err)
		}
		j.Dungeons[id] = d
	}
	if j.Dungeons[j.Home].ID == 0 || j.Dungeons[j.Field].ID == 0 {
		return fmt.Errorf("missing heroes home or field")
	}
	for name, o := range j.Objects {
		if j.Dungeons[o.Dungeon].ID == 0 || o.Boss != 0 && o.Boss != bosses[o.Dungeon] {
			return fmt.Errorf("unresolved heroes object %s in %d", name, o.Dungeon)
		}
	}
	for id, loc := range j.Locations {
		if loc.Dungeon == 0 {
			continue
		}
		found := false
		for _, r := range j.Dungeons[loc.Dungeon].Rooms {
			if int32(r.X) == loc.XY[0] && int32(r.Y) == loc.XY[1] {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("unresolved heroes location %d", id)
		}
	}
	return j.readBalance(a)
}

func loadJudgmentRooms(idx raidStartIndex, d *Dungeon, kind string, boss uint32) error {
	positions := map[[2]byte]bool{}
	foundBoss := false
	for i := range d.Rooms {
		r := &d.Rooms[i]
		pos := [2]byte{r.X, r.Y}
		if positions[pos] || len(r.Layered) != 0 || idx.maps[r.ID] == "" {
			return fmt.Errorf("invalid judgment room %d", r.ID)
		}
		positions[pos] = true
		var err error
		r.Source, err = ResolveScript(idx.archive, idx.maps[r.ID])
		if err != nil {
			return err
		}
		r.Monsters, err = projectMonsters(r.Source, d.Basis)
		if err != nil {
			return err
		}
		for _, m := range r.Monsters {
			if err := idx.monster(m.Template); err != nil {
				return err
			}
			if m.Template == boss {
				foundBoss = true
			}
		}
	}
	if !positions[d.Start] || !positions[d.Boss] || kind == "boss" && !foundBoss {
		return fmt.Errorf("missing heroes entrance, boss coordinate or actor %d", boss)
	}
	return nil
}
