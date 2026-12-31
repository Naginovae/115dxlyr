package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

func (s *Store) OpenOdyssey567(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
 CREATE TABLE IF NOT EXISTS odyssey_graduates567(character_id INTEGER PRIMARY KEY, original_options BLOB NOT NULL, source TEXT NOT NULL, graduated_at INTEGER NOT NULL);
 CREATE TABLE IF NOT EXISTS odyssey_clears567(character_id INTEGER NOT NULL, source TEXT NOT NULL,dungeon INTEGER NOT NULL,PRIMARY KEY(character_id,source,dungeon));
 CREATE TABLE IF NOT EXISTS odyssey_rewards567(character_id INTEGER NOT NULL,source TEXT NOT NULL,reward TEXT NOT NULL,PRIMARY KEY(character_id,source,reward));
 CREATE TABLE IF NOT EXISTS bag_rewards(character_id INTEGER NOT NULL,origin TEXT NOT NULL,slot INTEGER NOT NULL,template INTEGER NOT NULL,quantity INTEGER NOT NULL,PRIMARY KEY(character_id,origin));`)
	return err
}
func (s *Store) OdysseyGraduated(ctx context.Context, role int64) (bool, error) {
	var done bool
	e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM odyssey_graduates567 WHERE character_id=?)", role).Scan(&done)
	return done, e
}

type OdysseyState567 struct {
	Role      Role
	Completed []uint32
	Graduated bool
	Mail      int
}
type OdysseyRules567 struct {
	Rules    *catalog.Odyssey
	Journal  *catalog.OdysseyJournal567
	Starter  *catalog.Starter
	Quests   *catalog.QuestCatalog
	Gameplay *catalog.Gameplay
}

// A tier, its level and its rewards share one commit. Re-entry with dungeon=0
// reconciles old saves without inferring cleared maps from character level.
func (s *Store) SettleOdyssey567(ctx context.Context, role int64, c OdysseyRules567, dungeon uint32, town bool) (OdysseyState567, error) {
	var out OdysseyState567
	if c.Rules == nil || c.Journal == nil || c.Gameplay == nil || c.Starter == nil || c.Quests == nil || c.Journal.MaxLevel < 2 {
		return out, fmt.Errorf("missing Odyssey rules")
	}
	src := c.Rules.Source.Checksum
	if src == "" || c.Starter.Source.Checksum != src || c.Gameplay.Source.Checksum != src || c.Quests.Source.Checksum != src {
		return out, fmt.Errorf("Odyssey source mismatch")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	r, e := scanRosterRole(tx.QueryRowContext(ctx, rosterSelect+" AND c.id=?", role))
	if e != nil {
		return out, e
	}
	if r.Mode != CharacterModeOdyssey {
		return out, fmt.Errorf("only active Odyssey characters may advance")
	}
	prof, e := c.Starter.Profession(r.Profession)
	if e != nil {
		return out, e
	}
	var xp uint64
	var intro bool
	if e = tx.QueryRowContext(ctx, `SELECT coalesce((SELECT total FROM experience WHERE character_id=?),0),EXISTS(SELECT 1 FROM tutorial_progress WHERE character_id=? AND source=? AND complete=1)`, role, role, src).Scan(&xp, &intro); e != nil {
		return out, e
	}
	if dungeon != 0 {
		target, found := c.Rules.OdysseyLevelAfterClear(dungeon)
		allowed := false
		for _, t := range c.Rules.DungeonByLevel {
			if t.Dungeon == dungeon && uint32(r.Level) >= t.Level {
				allowed = true
			}
		}
		if !found || !allowed || !intro || target > uint32(c.Journal.MaxLevel) {
			return out, fmt.Errorf("invalid Odyssey clear %d at %d", dungeon, r.Level)
		}
		if target > uint32(r.Level) {
			want := c.Gameplay.ExperienceForLevel(byte(target))
			if want == 0 || c.Gameplay.Level(want) != byte(target) || xp >= want {
				return out, fmt.Errorf("inconsistent Odyssey experience at %d", target)
			}
			key := fmt.Sprintf("odyssey-level:%s:%d:%d", src, role, target)
			xp, _, e = addExperienceTx(ctx, tx, role, key, want-xp, c.Gameplay.Level)
			if e != nil {
				return out, e
			}
			r.Level = c.Gameplay.Level(xp)
			if uint32(r.Level) < target {
				return out, fmt.Errorf("incomplete Odyssey level receipt")
			}
		}
		if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO odyssey_clears567 VALUES(?,?,?)", role, src, dungeon); e != nil {
			return out, e
		}
	}
	if dungeon == 0 {
		// V3/4 stored a unique XP receipt per tier instead of a journal.
		for _, t := range c.Rules.GrowUpLevelOnClear {
			if t.Level > uint32(r.Level) {
				continue
			}
			key := fmt.Sprintf("odyssey-level:%s:%d:%d", src, role, t.Level)
			if _, e = tx.ExecContext(ctx, `INSERT OR IGNORE INTO odyssey_clears567 SELECT character_id,?,? FROM gameplay_events WHERE character_id=? AND event_key=? AND experience_delta>0`, src, t.Dungeon, role, key); e != nil {
				return out, e
			}
		}
	}
	rows, e := tx.QueryContext(ctx, "SELECT dungeon FROM odyssey_clears567 WHERE character_id=? AND source=? ORDER BY dungeon", role, src)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		var id uint32
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return out, e
		}
		out.Completed = append(out.Completed, id)
	}
	if e = rows.Close(); e != nil {
		return out, e
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if !intro {
		out.Role = r
		return out, tx.Commit()
	}
	level := uint32(r.Level)
	oldAwake := r.Awakening
	for _, a := range c.Rules.LevelAction {
		if a.Level > level {
			continue
		}
		for _, action := range a.Actions {
			if i := slices.Index([]string{"unlock support", "unlock magic stone", "unlock earring"}, action); i >= 0 {
				if e = UnlockEquipmentSlotTx(ctx, tx, role, i); e != nil {
					return out, e
				}
			}
			if i := slices.Index([]string{"first awakening", "second awakening", "third awakening"}, action); i >= 0 && prof.SupportsAwakening(r.Growth, byte(i+1)) {
				r.Awakening = max(r.Awakening, byte(i+1))
			}
		}
	}
	if oldAwake != r.Awakening {
		if r.Awakening == 3 {
			for id := range prof.SkillDefinitions {
				if prof.RetiredAwakeningSkill(id, r.Growth, oldAwake, 3) {
					if _, e = tx.ExecContext(ctx, "DELETE FROM learned_skills WHERE character_id=? AND source=? AND skill=? AND tree IN (0,1) AND level>0 AND spent>0", role, src, id); e != nil {
						return out, e
					}
				}
			}
		}
		if _, e = tx.ExecContext(ctx, "UPDATE characters SET awakening=? WHERE id=?", r.Awakening, role); e != nil {
			return out, e
		}
	}
	graduate := town && r.Level >= c.Journal.MaxLevel
	if e = odysseyQuests567(ctx, tx, c, r, prof.Job, town, graduate, xp); e != nil {
		return out, e
	}
	reward := func(k string, id, n uint32, legacy string) error {
		def, ok := c.Journal.Gifts[id]
		a := MailAttachment{Template: id, Kind: def.Kind, Count: n, StackLimit: def.StackLimit}
		if !ok || !(CNMail{Attachment: a}).Supported() {
			return fmt.Errorf("unsupported Odyssey mail attachment %d x%d", id, n)
		}
		res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO odyssey_rewards567 VALUES(?,?,?)`, role, src, k)
		if err != nil {
			return err
		}
		if rows, e := res.RowsAffected(); e != nil || rows == 0 {
			return e
		}
		if legacy != "" {
			var sent bool
			if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM bag_rewards WHERE character_id=? AND origin=? AND template=?)", role, legacy, id).Scan(&sent); err != nil || sent {
				return err
			}
		}
		raw, err := json.Marshal(MailAssets{Items: []MailAttachment{a}})
		if err != nil {
			return err
		}
		var mail int64
		err = tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key) VALUES(0,?,'阿拉德奥德赛','旅程奖励已送达，请查收。',?,1,?) RETURNING id`, role, time.Now().Unix(), fmt.Sprintf("odyssey:%s:%d:%s", src, role, k)).Scan(&mail)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)", mail, string(raw)); err != nil {
			return err
		}
		out.Mail++
		return nil
	}
	for _, id := range c.Rules.CreateReward {
		if e = reward(fmt.Sprintf("create:%d", id), id, 1, fmt.Sprintf("odyssey-create-reward:%s:%d:%d", src, role, id)); e != nil {
			return out, e
		}
	}
	for _, g := range c.Rules.LevelReward {
		if g.Level <= level {
			if e = reward(fmt.Sprintf("level:%d:%d", g.Level, g.Item), g.Item, 1, fmt.Sprintf("odyssey-level-reward:%s:%d:%d", src, role, g.Level)); e != nil {
				return out, e
			}
		}
	}
	for _, ch := range c.Journal.Chapters {
		if !slices.Contains(out.Completed, ch.Final) {
			continue
		}
		for i, g := range ch.Gifts {
			if e = reward(fmt.Sprintf("chapter:%d:%d:%d", ch.Final, i, g.Item), g.Item, g.Count, ""); e != nil {
				return out, e
			}
		}
	}
	if graduate {
		for _, id := range c.Rules.CompleteReward {
			if e = reward(fmt.Sprintf("complete:%d", id), id, 1, ""); e != nil {
				return out, e
			}
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO odyssey_graduates567 VALUES(?,?,?,?)", role, r.Options, src, time.Now().Unix()); e != nil {
			return out, e
		}
		// All existing consumers derive mode from options. Retain a copy of the
		// original creation answer above and only change that one field.
		r.Options[creationModeIndex] = 0
		if _, e = tx.ExecContext(ctx, "UPDATE characters SET options=? WHERE id=?", r.Options, role); e != nil {
			return out, e
		}
		r.Mode = CharacterModeOrdinary
		out.Graduated = true
	}
	out.Role = r
	if e = tx.Commit(); e != nil {
		return OdysseyState567{}, e
	}
	return out, nil
}

func odysseyQuests567(ctx context.Context, tx *sql.Tx, c OdysseyRules567, r Role, job string, town, graduate bool, xp uint64) error {
	src := c.Rules.Source.Checksum
	states := map[uint32]string{}
	rows, e := tx.QueryContext(ctx, "SELECT quest_id,status FROM quests WHERE character_id=? AND source=?", r.ID, src)
	if e != nil {
		return e
	}
	for rows.Next() {
		var id uint32
		var state string
		if e = rows.Scan(&id, &state); e != nil {
			rows.Close()
			return e
		}
		states[id] = state
	}
	if e = rows.Close(); e != nil {
		return e
	}
	if e = rows.Err(); e != nil {
		return e
	}
	omit := map[uint32]bool{}
	for _, q := range c.Rules.RemoveClearQuest {
		omit[q] = true
	}
	for _, b := range c.Rules.BranchQuest {
		if b.Level <= uint32(r.Level) {
			for _, q := range b.Quests {
				if q.Job == -1 || q.Job == int32(r.Profession) {
					omit[q.Quest] = true
				}
			}
		}
	}
	var ids []uint32
	include := func(id uint32) {
		if id == 0 || id >= 40000 || states[id] == "completed" || omit[id] {
			return
		}
		states[id] = "completed"
		ids = append(ids, id)
	}
	// The two automatic guides are triggered on town arrival. Their only
	// objective is accepting the guide, with an explicit zero reward.
	active := 0
	for _, state := range states {
		if state == "accepted" {
			active++
		}
	}
	for id, d := range c.Quests.Quests {
		if d.Grade != "[arad odyssey]" || d.Kind != "[quest accept]" || len(d.ObjectiveCells) != 0 || id == 0 || id >= 40000 {
			continue
		}
		if graduate || uint32(r.Level) > d.MaximumLevel {
			if states[id] == "accepted" {
				include(id)
			}
			continue
		}
		if !town || active >= 30 || states[id] != "" || uint32(r.Level) < d.MinimumLevel {
			continue
		}
		for k, cell := range d.Script.Cells {
			if cell.Type == 3 && cell.Text == "[auto accept]" && k+2 < len(d.Script.Cells) && d.Script.Cells[k+1].Text == "enter town" && d.Script.Cells[k+2].Value == -1 {
				if _, err := tx.ExecContext(ctx, "INSERT INTO quests(character_id,quest_id,source,status,remaining) VALUES(?,?,?,'accepted',0)", r.ID, id, src); err != nil {
					return err
				}
				states[id] = "accepted"
				active++
				break
			}
		}
	}
	for _, tier := range c.Rules.QuestClear {
		if tier.Level <= uint32(r.Level) {
			for _, q := range tier.Quests {
				include(q)
			}
		}
	}
	if graduate {
		for _, id := range catalog.MainStorySkipPlan(c.Quests, r.Level, job, r.Growth, states) {
			include(uint32(id))
		}
	}
	for _, id := range ids {
		result, err := tx.ExecContext(ctx, `INSERT INTO quests(character_id,quest_id,source,status,remaining) VALUES(?,?,?,'completed',0)
  ON CONFLICT(character_id,quest_id) DO UPDATE SET status='completed',remaining=0 WHERE quests.source=excluded.source`, r.ID, id, src)
		if err != nil {
			return err
		}
		if n, e := result.RowsAffected(); e != nil || n != 1 {
			return fmt.Errorf("Odyssey quest %d source conflict", id)
		}
		receipt, err := json.Marshal(QuestReceipt{Quest: uint16(id), Level: r.Level, Total: xp})
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO quest_receipts(character_id,quest_id,source,receipt) VALUES(?,?,?,?)", r.ID, id, src, string(receipt)); err != nil {
			return err
		}
	}
	return nil
}
