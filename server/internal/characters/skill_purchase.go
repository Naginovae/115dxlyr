package characters

import (
	"bytes"
	"context"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
	"slices"
)

type SkillChange struct {
	ID       uint16
	Decrease bool
	Amount   byte
}
type SkillPurchase struct {
	requireUnusedPage bool // local preset only, never set by packet decoding
	Reset             bool // only set by the separate C483 decoder
	Tree              byte
	Changes           []SkillChange
	FinalMode         byte
	Mode              byte
	Enhancement       []byte
	Evolution         []byte
}
type LearnedSkill struct {
	ID    uint16
	Level byte
	Spent uint32
}

func DecodeSkillPurchase(b []byte) (SkillPurchase, error) {
	var r SkillPurchase
	if len(b) < 8 || len(b)%8 != 0 {
		return r, fmt.Errorf("invalid skill purchase envelope")
	}
	r.Tree = b[0]
	if r.Tree == 255 {
		r.Tree = 0
	}
	n := int(b[1])
	if r.Tree > 1 || 2+n*4+4 > len(b) {
		return r, fmt.Errorf("invalid skill purchase count/tree")
	}
	seen := map[uint16]bool{}
	for i := 0; i < n; i++ {
		o := 2 + i*4
		id := binary.LittleEndian.Uint16(b[o:])
		if id == 0 || seen[id] || b[o+2] > 1 || b[o+3] == 0 {
			return r, fmt.Errorf("invalid skill rank change")
		}
		seen[id] = true
		r.Changes = append(r.Changes, SkillChange{id, b[o+2] == 1, b[o+3]})
	}
	// The client can submit customization without changing an SP rank.
	// Two independently flagged blocks follow the automatic and mode bytes.
	tail := b[2+n*4:]
	r.FinalMode, r.Mode = tail[0], tail[1]
	tail = tail[2:]
	if r.FinalMode > 3 || r.Mode > 3 || (r.FinalMode > 1 && r.Mode != 0) {
		return r, fmt.Errorf("invalid skill learning mode")
	}
	readBlock := func(size int) ([]byte, error) {
		if len(tail) < 1 || tail[0] > 1 {
			return nil, fmt.Errorf("invalid skill option flag")
		}
		present := tail[0] != 0
		tail = tail[1:]
		if !present {
			return nil, nil
		}
		if len(tail) < size {
			return nil, fmt.Errorf("incomplete skill customization")
		}
		block := bytes.Clone(tail[:size])
		tail = tail[size:]
		return block, nil
	}
	var err error
	if r.Enhancement, err = readBlock(21); err != nil {
		return r, err
	}
	if r.Evolution, err = readBlock(40); err != nil {
		return r, err
	}
	if n == 0 && r.Enhancement == nil && r.Evolution == nil {
		return r, fmt.Errorf("empty skill purchase")
	}
	// The observed CN customization request has a five-byte opaque
	// trailer followed by up to seven bytes of alignment. Retain support
	// for old SP-only captures with a shorter trailer.
	if r.Enhancement != nil || r.Evolution != nil {
		if r.FinalMode > 1 || len(tail) < 5 || len(tail) > 12 || len(bytes.Trim(tail[5:], "\x00")) > 0 {
			return r, fmt.Errorf("invalid skill customization trailer")
		}
	} else if len(tail) > 12 {
		return r, fmt.Errorf("unexpected skill purchase trailer")
	}
	return r, nil
}
func (s *Store) LoadLearnedSkills(ctx context.Context, role int64, source string) ([2][]LearnedSkill, error) {
	var out [2][]LearnedSkill
	if e := s.OpenLearnedSkills(ctx); e != nil {
		return out, e
	}
	rows, e := s.db.QueryContext(ctx, "SELECT tree,skill,level,spent,source FROM learned_skills WHERE character_id=? ORDER BY skill", role)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var tree int
		var v LearnedSkill
		var src string
		if e = rows.Scan(&tree, &v.ID, &v.Level, &v.Spent, &src); e != nil {
			return out, e
		}
		if tree < 0 || tree > 1 || src != source {
			return out, fmt.Errorf("learned skill source mismatch")
		}
		out[tree] = append(out[tree], v)
	}
	return out, rows.Err()
}

// SkillPagePreview constructs the client refresh from the uncommitted ranks.
// It must not access the store. Invalid layouts or unencodable packets roll
// back the entire operation, including SP and customizations.
type SkillPagePreview func([2][]LearnedSkill, [2]uint16, [2]SkillOptions) (SkillLayout, error)

func (s *Store) PurchaseSkills(ctx context.Context, role int64, request SkillPurchase, p catalog.Profession, base [2]map[uint16]byte, g catalog.Gameplay) ([2][]LearnedSkill, [2]uint16, error) {
	return s.ApplySkillPage(ctx, role, request, p, base, g, nil)
}

// ApplySkillPage handles either an ordinary purchase or a page reset.
// A reset always requires a matching rebuilt layout before committing.
func (s *Store) ApplySkillPage(ctx context.Context, role int64, request SkillPurchase, p catalog.Profession, base [2]map[uint16]byte, g catalog.Gameplay, preview SkillPagePreview) ([2][]LearnedSkill, [2]uint16, error) {
	var out [2][]LearnedSkill
	var remaining [2]uint16
	hasChanges := len(request.Changes) != 0 || request.Enhancement != nil || request.Evolution != nil
	if request.Tree > 1 || request.Reset && (hasChanges || preview == nil || request.Mode > 1) || !request.Reset && !hasChanges || g.Source.Checksum == "" {
		return out, remaining, fmt.Errorf("invalid skill purchase")
	}
	if e := s.OpenLearnedSkills(ctx); e != nil {
		return out, remaining, e
	}
	if preview != nil {
		if _, e := s.LoadSkillLayout(ctx, role, g.Source.Checksum); e != nil {
			return out, remaining, e
		}
	}
	if request.Reset {
		if _, e := s.db.ExecContext(ctx, expertStateTable); e != nil {
			return out, remaining, e
		}
	}
	// The skill contract raises the learning-level check only. It does
	// not add SP or unlock a later awakening, evolution or breakthrough.
	bonus := s.skillContractBonus(ctx, role)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, remaining, e
	}
	defer tx.Rollback()
	var level, profession, awakening byte
	var options []byte
	if e = tx.QueryRowContext(ctx, "SELECT level,profession,options,awakening FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&level, &profession, &options, &awakening); e != nil {
		return out, remaining, e
	}
	if profession != p.ID {
		return out, remaining, fmt.Errorf("skill profession not owned")
	}
	growth := CreationGrowth(options)
	total, e := g.LevelSP(level)
	if e != nil {
		return out, remaining, e
	}
	saved := [2]map[uint16]LearnedSkill{{}, {}}
	levels := [2]map[uint16]byte{{}, {}}
	for tree := range levels {
		for id, rank := range base[tree] {
			levels[tree][id] = rank
		}
	}
	rows, e := tx.QueryContext(ctx, "SELECT tree,skill,level,spent,source FROM learned_skills WHERE character_id=?", role)
	if e != nil {
		return out, remaining, e
	}
	for rows.Next() {
		var tree int
		var v LearnedSkill
		var src string
		if e = rows.Scan(&tree, &v.ID, &v.Level, &v.Spent, &src); e != nil {
			rows.Close()
			return out, remaining, e
		}
		if tree < 0 || tree > 1 || src != g.Source.Checksum {
			rows.Close()
			return out, remaining, fmt.Errorf("learned state source mismatch")
		}
		saved[tree][v.ID] = v
		levels[tree][v.ID] = max(v.Level, base[tree][v.ID])
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, remaining, e
	}
	tree := request.Tree
	if request.requireUnusedPage {
		if !s.skillEnhancement567 || profession != 3 || growth != 2 || level != 115 || awakening != 3 || tree != 0 {
			return out, remaining, fmt.Errorf("summoner preset requires an awakened level-115 summoner")
		}
		for _, page := range saved {
			for _, sk := range page {
				if sk.Spent != 0 {
					return out, remaining, ErrPresetInUse
				}
			}
		}
		pending := make([]SkillChange, 0, len(request.Changes))
		for _, change := range request.Changes {
			already := levels[tree][change.ID]
			free := base[tree][change.ID]
			// A zero-SP rank already at the desired level needs no change.
			if int(already) == int(free)+int(change.Amount) && !change.Decrease {
				continue
			}
			if already != free {
				return out, remaining, ErrPresetInUse
			}
			pending = append(pending, change)
		}
		request.Changes = pending
		pages, err := readSkillOptions(ctx, tx, role, g.Source.Checksum)
		if err != nil {
			return out, remaining, err
		}
		empty := emptySkillOptions()
		if !bytes.Equal(pages[tree].Enhancement, empty.Enhancement) || !bytes.Equal(pages[tree].Evolution, empty.Evolution) {
			return out, remaining, ErrPresetInUse
		}
	}
	if request.Reset {
		if e = resetSkillPage(ctx, tx, role, tree, g.Source.Checksum, saved[tree]); e != nil {
			return out, remaining, e
		}
	}
	// Automatic allocation is one batch. A skill may precede the skill
	// it depends on, so calculate all final ranks before testing any cost.
	before := make(map[uint16]byte, len(request.Changes))
	changed := make(map[uint16]bool, len(request.Changes))
	for _, change := range request.Changes {
		if changed[change.ID] || change.ID == 0 || change.Amount == 0 {
			return out, remaining, fmt.Errorf("invalid or repeated skill rank change")
		}
		old := levels[tree][change.ID]
		before[change.ID], changed[change.ID] = old, true
		target := int(old) + int(change.Amount)
		if change.Decrease {
			target = int(old) - int(change.Amount)
		}
		if target < 0 || target > 255 {
			return out, remaining, fmt.Errorf("skill rank out of range")
		}
		levels[tree][change.ID] = byte(target)
	}
	for _, change := range request.Changes {
		target := levels[tree][change.ID]
		cost, e := p.AwakenedSkillLearningCost(change.ID, before[change.ID], target, base[tree][change.ID], byte(min(255, int(level)+bonus)), growth, awakening, levels[tree])
		if e != nil {
			return out, remaining, fmt.Errorf("skill %d rank %d: %w", change.ID, target, e)
		}
		saved[tree][change.ID] = LearnedSkill{change.ID, target, cost}
	}
	if !request.Reset {
		if e = p.ValidateSkillDependencies(levels[tree], changed); e != nil {
			return out, remaining, e
		}
		if e = s.applySkillOptions(ctx, tx, role, request, p, growth, level, awakening, levels[tree], g.Source.Checksum); e != nil {
			return out, remaining, e
		}
	}
	// 与 RemainingSkillPoints 一致:SP 是一个共用池。按树各算会把没学过东西的第二棵树
	// 的剩余发成整池,客户端进图门槛就会把角色当成"一点没花"(见 skill_points.go 的实测)。
	shared := uint64(0)
	for t := range saved {
		for _, v := range saved[t] {
			shared += uint64(v.Spent)
			out[t] = append(out[t], v)
		}
		slices.SortFunc(out[t], func(a, b LearnedSkill) int { return int(a.ID) - int(b.ID) })
	}
	if shared > uint64(total) {
		return out, remaining, fmt.Errorf("insufficient source SP: need %d, available %d", shared, total)
	}
	for t := range remaining {
		remaining[t] = total - uint16(shared)
	}
	for _, c := range request.Changes {
		v := saved[tree][c.ID]
		if _, e = tx.ExecContext(ctx, "INSERT INTO learned_skills VALUES(?,?,?,?,?,?) ON CONFLICT(character_id,tree,skill) DO UPDATE SET level=excluded.level,spent=excluded.spent WHERE learned_skills.source=excluded.source", role, tree, v.ID, v.Level, v.Spent, g.Source.Checksum); e != nil {
			return out, remaining, e
		}
	}
	if preview != nil {
		var options [2]SkillOptions
		if awakening == 3 {
			options, e = readSkillOptions(ctx, tx, role, g.Source.Checksum)
			if e != nil {
				return out, remaining, e
			}
		}
		layout, err := preview(out, remaining, options)
		if err != nil {
			return out, remaining, err
		}
		if request.Reset || len(request.Changes) > 0 {
			if err = saveSkillLayout(ctx, tx, role, g.Source.Checksum, layout); err != nil {
				return out, remaining, err
			}
		}
	}
	return out, remaining, tx.Commit()
}
