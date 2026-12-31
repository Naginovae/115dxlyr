package characters

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"dnflocal/internal/catalog"
)

const v5Level = 115

// V5RoleKit is shared across a single offline batch. The catalog checksum is
// taken from the quest data and checked by both native catalog readers.
type V5RoleKit struct {
	starter  catalog.Starter
	gameplay catalog.Gameplay
	quests   catalog.QuestCatalog
}

func LoadV5RoleKit(dir string) (*V5RoleKit, error) {
	qc, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if err != nil {
		return nil, fmt.Errorf("任务目录: %w", err)
	}
	source := qc.Source.Checksum
	if source == "" || len(qc.Quests) == 0 {
		return nil, fmt.Errorf("任务目录缺少来源或任务")
	}
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), source)
	if err != nil {
		return nil, fmt.Errorf("职业目录: %w", err)
	}
	g, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), source)
	if err != nil {
		return nil, fmt.Errorf("成长目录: %w", err)
	}
	if xp := g.ExperienceForLevel(v5Level); xp == 0 || g.Level(xp) != v5Level {
		return nil, fmt.Errorf("成长目录缺少 %d 级经验", v5Level)
	}
	if _, err := g.LevelSP(v5Level); err != nil {
		return nil, fmt.Errorf("成长目录缺少 %d 级技能点: %w", v5Level, err)
	}
	// The desktop tool keeps the kit between batches. Keep only the XP,
	// SP and starter item tables, not the full dungeon and drop catalog.
	growth := catalog.Gameplay{
		Source: g.Source, ExperienceThresholds: g.ExperienceThresholds,
		Items: make(map[uint32]catalog.Item),
		Rules: map[string]catalog.Script{"etc/sptable.etc": g.Rules["etc/sptable.etc"]},
	}
	for _, p := range starter.Professions {
		for _, branch := range p.Branches {
			for _, id := range branch.Equipment {
				if item, ok := g.Items[id]; id != 0 && ok {
					growth.Items[id] = item
				}
			}
		}
	}
	return &V5RoleKit{starter: starter, gameplay: growth, quests: qc}, nil
}

func (k *V5RoleKit) landing(r Role) (Position, error) {
	if k == nil || k.starter.Source.Checksum == "" {
		return Position{}, fmt.Errorf("尚未加载建号目录")
	}
	if r.Mode != CharacterModeOrdinary || r.Level > v5Level {
		return Position{}, fmt.Errorf("仅支持 %d 级以内的普通角色", v5Level)
	}
	p, err := k.starter.Profession(r.Profession)
	if err != nil || !p.SupportsAwakening(r.Growth, 3) {
		return Position{}, fmt.Errorf("职业 %d 转职 %d 在当前目录不支持三觉", r.Profession, r.Growth)
	}
	if _, err = p.CreationPreset(r.Options, v5Level); err != nil {
		return Position{}, err
	}
	route, err := k.starter.TutorialFor(p.Job, 0)
	if err != nil {
		return Position{}, err
	}
	return Position{Town: route.Town, Area: route.Area, X: route.X, Y: route.Y}, nil
}

// V5Create and V5Repair are for a disposable offline copy only. Normal store
// methods own their transactions. Publish the copy only if the whole batch
// succeeds, including any later mail and armory grants.
func (s *Store) V5Create(ctx context.Context, k *V5RoleKit, name string, profession, growth byte) (Role, error) {
	if !ValidName(name) || growth == 0 {
		return Role{}, fmt.Errorf("无效角色名或未选择转职")
	}
	options := make([]byte, 12)
	options[4], options[6] = 255, growth
	landing, err := k.landing(Role{Profession: profession, Growth: growth, Options: options})
	if err != nil {
		return Role{}, err
	}
	available, err := s.Available(ctx, name)
	if err != nil {
		return Role{}, err
	}
	if !available {
		return Role{}, fmt.Errorf("角色名 %q 已被使用", name)
	}
	// Create checks the local account's capacity and allocates its first
	// free slot inside the same transaction as the unique name insert.
	r, err := s.Create(ctx, name, profession, options)
	if err != nil {
		return Role{}, err
	}
	return s.v5Progress(ctx, k, r, landing, true)
}

func (s *Store) V5Repair(ctx context.Context, k *V5RoleKit, id int64) (Role, error) {
	r, err := scanRosterRole(s.db.QueryRowContext(ctx, rosterSelect+" AND c.id=?", id))
	if err != nil {
		return Role{}, fmt.Errorf("读取本地角色 %d: %w", id, err)
	}
	landing, err := k.landing(r)
	if err != nil {
		return Role{}, err
	}
	return s.v5Progress(ctx, k, r, landing, false)
}

func (s *Store) v5Progress(ctx context.Context, k *V5RoleKit, r Role, landing Position, create bool) (Role, error) {
	if _, err := SelectSuccess565Completed(r, true); err != nil {
		return Role{}, fmt.Errorf("无法生成角色 %d 的选角数据: %w", r.ID, err)
	}
	for _, open := range []func(context.Context) error{s.OpenGameplay, s.OpenWorld, s.OpenQuests, s.OpenInventoryUpgrade} {
		if err := open(ctx); err != nil {
			return Role{}, err
		}
	}
	initial, err := s.EnsureInitial(ctx, r, k.starter)
	if err != nil {
		return Role{}, fmt.Errorf("初始技能: %w", err)
	}
	if create || r.Level == 1 && initial.BirthStage == "pending" {
		if err := s.EnsureInitialEquipment(ctx, r, k.starter, k.gameplay); err != nil {
			return Role{}, fmt.Errorf("初始装备: %w", err)
		}
	}
	result, err := s.FinishTutorial(ctx, r.ID, &k.gameplay, landing)
	if err != nil {
		return Role{}, fmt.Errorf("新手教程: %w", err)
	}
	target := k.gameplay.ExperienceForLevel(v5Level)
	xp := result.Total
	if xp < target || result.Level < v5Level {
		// A previous repair event can still exist when a damaged save lost
		// its experience row. The actual shortfall governs each new repair.
		key := fmt.Sprintf("v5:%d:xp:%d", r.ID, time.Now().UnixNano())
		xp, _, err = s.AddExperience(ctx, r.ID, key, max(xp, target)-xp, k.gameplay.Level)
		if err != nil {
			return Role{}, err
		}
	}
	if k.gameplay.Level(xp) != v5Level {
		return Role{}, fmt.Errorf("经验 %d 与 %d 级不匹配", xp, v5Level)
	}
	r.Level = v5Level
	if _, err = s.EnsureInitial(ctx, r, k.starter); err != nil {
		return Role{}, err
	}
	if err = s.v5UnlockSlots(ctx, k, r.ID, xp, create); err != nil {
		return Role{}, err
	}
	if _, err = s.SkipMainStory(ctx, r.ID, &k.starter, &k.quests); err != nil {
		return Role{}, fmt.Errorf("主线: %w", err)
	}
	if _, err = s.AcceptStoryDigest(ctx, r.ID); err != nil {
		return Role{}, err
	}
	for r.Awakening < 3 {
		r, err = s.Awaken(ctx, r.ID, r.Awakening+1, &k.starter, &k.quests)
		if err != nil {
			return Role{}, fmt.Errorf("觉醒: %w", err)
		}
	}
	if _, err = s.RemainingSkillPoints(ctx, r.ID, r.Level, k.gameplay); err != nil {
		return Role{}, fmt.Errorf("技能点校验: %w", err)
	}
	if create {
		if _, err = s.CollectGold(ctx, r.ID, fmt.Sprintf("v5:%d:gold", r.ID), 100_000_000); err != nil {
			return Role{}, err
		}
	}
	return r, nil
}

func (s *Store) v5UnlockSlots(ctx context.Context, k *V5RoleKit, id int64, xp uint64, create bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if create {
		if err := s.ensureVaultTables(ctx, tx); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO character_vaults(character_id,slots) VALUES(?,?)", id, vaultCapacities55[len(vaultCapacities55)-1]); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO inventory_expansion_v110(character_id,level) VALUES(?,?)", id, len(inventoryUpgradeTickets55)); err != nil {
			return err
		}
	}
	source := k.quests.Source.Checksum
	// In an interrupted older save, a matching receipt proves that an active
	// objective was already settled. Keep the original receipt and rewards.
	if _, err := tx.ExecContext(ctx, `UPDATE quests SET status='completed',remaining=0
		WHERE character_id=? AND source=? AND (status<>'completed' OR remaining<>0)
		AND EXISTS(SELECT 1 FROM quest_receipts r WHERE r.character_id=quests.character_id
		AND r.quest_id=quests.quest_id AND r.source=quests.source)`, id, source); err != nil {
		return err
	}
	for idx, quest := range [...]uint16{649, 650, 2636} {
		d, ok := k.quests.Quests[uint32(quest)]
		if !ok || d.Grade != "[side]" || d.Kind != "[meet npc]" || len(d.RewardCells) != 1 ||
			d.RewardCells[0].Type != 0 || d.RewardCells[0].Value != int32(idx) {
			return fmt.Errorf("槽位任务 %d 与当前目录不匹配", quest)
		}
		if err := completeSlotQuestTx(ctx, tx, id, source, quest, idx, xp, v5Level); err != nil {
			return err
		}
	}
	return tx.Commit()
}
