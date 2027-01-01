package characters

import (
	"context"
	"database/sql"
	"fmt"

	"dnflocal/internal/catalog"
)

// Keep the original table name for existing saves. Each event has disjoint
// quest IDs, and reads and claims are scoped to the enabled event and source.
const createRoadCompletions = `CREATE TABLE IF NOT EXISTS primeval_road_quests(
	account TEXT NOT NULL,source TEXT NOT NULL,quest_id INTEGER NOT NULL,
	PRIMARY KEY(account,source,quest_id))`

// EnablePrimevalRoadQuests is called during startup only, after validation
// of the three [synchronization account quest] records. Keep acceptance,
// objective progress, inventory and receipts local to the character.
func (s *Store) EnablePrimevalRoadQuests(q *catalog.QuestCatalog) error {
	if q == nil || len(q.Source.Checksum) != 64 {
		return fmt.Errorf("missing primeval road quest catalog")
	}
	for _, id := range []uint32{catalog.PrimevalRoadIntro, 26588, 26589} {
		d := q.Quests[id]
		if d.ID != id || !d.PrimevalRoadActive() {
			return fmt.Errorf("inactive primeval road quest %d", id)
		}
	}
	if _, err := s.db.Exec(createRoadCompletions); err != nil {
		return err
	}
	s.roadQuestSource = q.Source.Checksum
	return nil
}

// EnableDestiny3Quests is called only after installing the 2026 event town.
// A reused event number or a partial quest chain cannot enable sharing.
func (s *Store) EnableDestiny3Quests(q *catalog.QuestCatalog) error {
	if q == nil || len(q.Source.Checksum) != 64 {
		return fmt.Errorf("missing destiny3 quest catalog")
	}
	for _, id := range []uint32{catalog.Destiny3Intro, catalog.Destiny3Visit, catalog.Destiny3Clear} {
		d := q.Quests[id]
		if d.ID != id || !d.Destiny3Active() {
			return fmt.Errorf("inactive destiny3 quest %d", id)
		}
	}
	if _, err := s.db.Exec(createRoadCompletions); err != nil {
		return err
	}
	s.destiny3QuestSource = q.Source.Checksum
	return nil
}

func (s *Store) EnableAscension567Quests(q *catalog.QuestCatalog) error {
	if q == nil || len(q.Source.Checksum) != 64 {
		return fmt.Errorf("missing ascension quest catalog")
	}
	for id := uint32(26606); id <= 26609; id++ {
		if d := q.Quests[id]; d.ID != id || !d.Ascension567Active() {
			return fmt.Errorf("inactive ascension quest %d", id)
		}
	}
	if _, err := s.db.Exec(createRoadCompletions); err != nil {
		return err
	}
	s.ascensionQuestSource = q.Source.Checksum
	return nil
}

// The account shares the storyline, but the two quest items are in the
// inventory of the role that completed 26607. Only that role can deliver them.
func (s *Store) Ascension567CanContinue(ctx context.Context, role int64, source string) (bool, error) {
	if !s.accountQuestEvents(source).ascension {
		return false, nil
	}
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM quest_receipts WHERE character_id=? AND quest_id=26607 AND source=?)`, role, source).Scan(&ok)
	return ok, err
}

func (s *Store) EnableCloisterQuests(q *catalog.QuestCatalog) error {
	if q == nil || len(q.Source.Checksum) != 64 || !q.Quests[catalog.CloisterIntro].CloisterActive() || !q.Quests[catalog.CloisterVisit].CloisterActive() {
		return fmt.Errorf("missing nightmare cloister quest chain")
	}
	if _, err := s.db.Exec(createRoadCompletions); err != nil {
		return err
	}
	s.cloisterQuestSource = q.Source.Checksum
	return nil
}

type accountQuestEvents struct {
	road, destiny3, ascension, epilo, cloister bool
}

func (s *Store) accountQuestEvents(source string) accountQuestEvents {
	return accountQuestEvents{
		road:      source != "" && source == s.roadQuestSource,
		destiny3:  source != "" && source == s.destiny3QuestSource,
		ascension: source != "" && source == s.ascensionQuestSource,
		epilo:     source != "" && source == s.epiloQuestSource567,
		cloister:  source != "" && source == s.cloisterQuestSource,
	}
}

func (events accountQuestEvents) name(id uint16) string {
	switch id {
	case catalog.EpilogueQuest567:
		if events.epilo {
			return "Michaela epilogue"
		}
	case catalog.CloisterIntro, catalog.CloisterVisit:
		if events.cloister {
			return "噩梦回廊"
		}
	case catalog.PrimevalRoadIntro, 26588, catalog.PrimevalRoadMaterialQuest:
		if events.road {
			return "太初之路"
		}
	case catalog.Destiny3Intro, catalog.Destiny3Visit, catalog.Destiny3Clear:
		if events.destiny3 {
			return "命运抉择：神之试炼"
		}
	case 26606, 26607, 26608, 26609:
		if events.ascension {
			return "登仙录·引途秘卷"
		}
	}
	return ""
}

// Completed account records shadow an obsolete local acceptance, including
// on characters created after the event. Preserve stale source mismatches so
// the original integrity check in Quests can still report them.
const questsWithAccountCompletions = `
	WITH done AS (
		SELECT quest_id,source FROM primeval_road_quests
		WHERE account=(SELECT account FROM characters WHERE id=?) AND source=?
			AND ((? AND quest_id IN (26598,26588,26589))
			  OR (? AND quest_id IN (26585,26586,26587))
			  OR (? AND quest_id BETWEEN 26606 AND 26609)
			  OR (? AND quest_id=23159)
			  OR (? AND quest_id IN (26533,26534))))
	SELECT quest_id,status,remaining,source FROM quests
	WHERE character_id=? AND (source<>? OR quest_id NOT IN (SELECT quest_id FROM done))
	UNION ALL
	SELECT quest_id,'completed',0,source FROM done ORDER BY quest_id`

// The claim is committed together with the ordinary quest receipt. Failed
// material consumption, a full bag, or a rollback cannot use up the claim.
func claimAccountQuest(ctx context.Context, tx *sql.Tx, role int64, source string, id uint16, event string) error {
	res, err := tx.ExecContext(ctx, `INSERT INTO primeval_road_quests(account,source,quest_id)
		SELECT account,?,? FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'
		ON CONFLICT(account,source,quest_id) DO NOTHING`, source, id, role)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("该账号已完成%s任务 %d，不能重复领取。", event, id)
	}
	return nil
}
