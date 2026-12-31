package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
)

// Event 4171 (destiny2-2021) is shared by the account. Paid is a bitmap
// of the five daily boss rewards. Relics holds effect IDs, not mail item IDs.
type DestinyProfile struct {
	Angel                            int
	Bless, Sins                      [7]int
	Relics                           [3]uint32
	Chapters, StoryViewed            int
	FinalCleared, AuraPaid, BookPaid bool
	RelicMask                        uint32
	Day, StoryWeek, Paid             int
}

const (
	destinyMaxAngel   = 130000
	destinyMaxSin     = 77000
	destinyRelicBase  = 400311032
	destinyRelicCount = 24
	destinyChestBase  = 490023499
)

var (
	destinyBlessCaps  = [7]int{5, 5, 5, 3, 5, 5, 5}
	destinyBlessCosts = [7]int{5000, 6000, 3000, 5000, 3000, 3000, 3000}
	destinySinCaps    = [7]int{5, 5, 5, 1, 1, 3, 3}
	destinySinCosts   = [7]int{2000, 3000, 3000, 5000, 5000, 5000, 4000}
	errDestinyAction  = errors.New("invalid destiny allocation or action")
)

func destinyCost(ranks, caps, costs [7]int) int {
	total := 0
	for i, rank := range ranks {
		if rank < 0 || rank > caps[i] {
			return -1
		}
		total += rank * costs[i]
	}
	return total
}

func (p DestinyProfile) SinCost() int {
	return destinyCost(p.Sins, destinySinCaps, destinySinCosts)
}

func (p DestinyProfile) valid() bool {
	bless := destinyCost(p.Bless, destinyBlessCaps, destinyBlessCosts)
	sins := p.SinCost()
	if bless < 0 || bless > p.Angel || p.Angel > destinyMaxAngel ||
		sins < 0 || sins > destinyMaxSin || (!p.FinalCleared && (sins != 0 || p.AuraPaid || p.RelicMask != 0)) ||
		p.StoryViewed < 0 || p.StoryViewed > p.Chapters || p.Chapters > 6 || (p.BookPaid && p.Chapters < 6) ||
		p.Day < -1 || p.StoryWeek < -1 || p.Paid < 0 || p.Paid > 31 || p.RelicMask>>destinyRelicCount != 0 {
		return false
	}
	var worn uint32
	for _, item := range p.Relics {
		if item == 0 {
			continue
		}
		index := item - destinyRelicBase
		if index >= destinyRelicCount || p.RelicMask&(1<<index) == 0 || worn&(1<<index) != 0 {
			return false
		}
		worn |= 1 << index
	}
	return true
}

// Acquire the SQLite write lock before reading any state that a callback
// might change. This serializes clears, point edits and equips across roles
// and even separate connections to the same save.
func (s *Store) destiny(ctx context.Context, role int64, edit func(*DestinyProfile, *sql.Tx, string) error) (DestinyProfile, error) {
	var empty DestinyProfile
	if role <= 0 {
		return empty, sql.ErrNoRows
	}
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS destiny2_4171(
		account TEXT PRIMARY KEY, profile TEXT NOT NULL)`); err != nil {
		return empty, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	if edit != nil {
		if _, err := tx.ExecContext(ctx, `INSERT INTO destiny2_4171(account,profile)
			SELECT account,'{"Day":-1,"StoryWeek":-1}' FROM characters WHERE id=? AND account='local-stage1'
			ON CONFLICT(account) DO NOTHING`, role); err != nil {
			return empty, err
		}
	}
	var account string
	var raw sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT c.account,d.profile FROM characters c
		LEFT JOIN destiny2_4171 d ON d.account=c.account WHERE c.id=? AND c.account='local-stage1'`,
		role).Scan(&account, &raw); err != nil {
		return empty, err
	}
	current := &DestinyProfile{Day: -1, StoryWeek: -1}
	if raw.Valid {
		// Never reset an unreadable save and make already-paid rewards eligible again.
		if err := json.Unmarshal([]byte(raw.String), &current); err != nil || current == nil || !current.valid() {
			return empty, errors.New("invalid saved destiny profile")
		}
	}
	if edit == nil {
		return *current, nil
	}
	next := *current
	if err := edit(&next, tx, account); err != nil {
		return *current, err
	}
	if !next.valid() {
		return *current, errDestinyAction
	}
	if next != *current {
		raw, err := json.Marshal(next)
		if err != nil {
			return *current, err
		}
		var saved int
		if err := tx.QueryRowContext(ctx, `UPDATE destiny2_4171 SET profile=? WHERE account=? RETURNING 1`, string(raw), account).Scan(&saved); err != nil {
			return *current, err
		}
	}
	if err := tx.Commit(); err != nil {
		return *current, err
	}
	return next, nil
}

func (s *Store) DestinyStatus(ctx context.Context, role int64) (DestinyProfile, error) {
	return s.destiny(ctx, role, nil)
}

// DestinyAction applies C681's one-based rank edits. Rank costs reserve
// points from Angel without consuming the account's earned total.
func (s *Store) DestinyAction(ctx context.Context, role int64, action, id uint32) (DestinyProfile, error) {
	return s.destiny(ctx, role, func(p *DestinyProfile, _ *sql.Tx, _ string) error {
		switch action {
		case 1, 2, 4, 5:
			if id < 1 || id > 7 || (action >= 4 && !p.FinalCleared) {
				return errDestinyAction
			}
			ranks := &p.Bless
			if action >= 4 {
				ranks = &p.Sins
			}
			if action == 1 || action == 4 {
				ranks[id-1]++
			} else {
				ranks[id-1]--
			}
		case 3:
			p.Bless = [7]int{}
		case 6:
			p.Sins = [7]int{}
		case 7:
			if id != 0 {
				return errDestinyAction
			}
			p.StoryViewed = p.Chapters
		case 8: // In-dungeon activation is not a permanent point edit.
		case 9:
			if id > 1 {
				return errDestinyAction
			}
		default:
			return errDestinyAction
		}
		return nil
	})
}

// DestinyEquip validates ownership and uniqueness of the final three slots.
func (s *Store) DestinyEquip(ctx context.Context, role int64, item, slot uint32) (DestinyProfile, error) {
	return s.destiny(ctx, role, func(p *DestinyProfile, _ *sql.Tx, _ string) error {
		if slot >= uint32(len(p.Relics)) {
			return errDestinyAction
		}
		p.Relics[slot] = item
		return nil
	})
}

func destinyBonus(sins int) int {
	switch {
	case sins >= 60000:
		return 50
	case sins >= 45000:
		return 40
	case sins >= 30000:
		return 30
	case sins >= 15000:
		return 20
	case sins >= 10000:
		return 10
	}
	return 0
}

// N97 carries one item per envelope. Receipts for chests are daily, while
// aura, book and individual relics are once per account.
func mailDestinyReward(ctx context.Context, tx *sql.Tx, account string, role, created int64, day int, reward MailAttachment) error {
	key := fmt.Sprintf("destiny2-2021:%s:%d", account, reward.Template)
	if reward.Template >= destinyChestBase && reward.Template < destinyChestBase+5 {
		key += fmt.Sprintf(":%d", day)
	}
	payload, err := json.Marshal(MailAssets{Items: []MailAttachment{reward}})
	if err != nil {
		return err
	}
	var id int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key)
		VALUES(0,?,'地下城系统','命运抉择：混沌的余响',?,1,?) RETURNING id`, role, created, key).Scan(&id); err != nil {
		return err
	}
	return tx.QueryRowContext(ctx, `INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?) RETURNING mail_id`,
		id, string(payload)).Scan(&id)
}

// DestinyClear is called only after the active run accepts its boss node.
// sinCost and relicBoss are server snapshots from entry. Mid-run edits to
// Sins must not increase or decrease rewards for the run already in progress.
func (s *Store) DestinyClear(ctx context.Context, role int64, stage, points, sinCost int, relicBoss bool, now time.Time) (DestinyProfile, int, uint32, error) {
	// Grid 1 has one boss, nine ordinary nodes, two shops, rest and elite.
	// The smallest rank costs 2000, ruling out 1000 and max minus 1000.
	if stage < 0 || stage > 4 || points < 200+100*stage || points > 1400+240*stage ||
		sinCost < 0 || sinCost > destinyMaxSin || sinCost%1000 != 0 || sinCost == 1000 || sinCost == destinyMaxSin-1000 ||
		(relicBoss && sinCost != destinyMaxSin) || now.Unix() <= 0 {
		return DestinyProfile{}, 0, 0, errors.New("invalid destiny clear")
	}
	// Event 4171 uses midnight at the game offset, not the fatigue reset hour.
	offset := 8 * 60
	if policy := s.policy.DailyFatigueReset; policy != nil {
		offset = policy.UTCOffsetMinutes
	}
	day := int((now.Unix() + int64(offset)*60) / 86400)
	week := (day - 3) / 7 // Sunday
	if err := s.OpenMail(ctx); err != nil {
		return DestinyProfile{}, 0, 0, err
	}
	var gain int
	var chest uint32
	profile, err := s.destiny(ctx, role, func(p *DestinyProfile, tx *sql.Tx, account string) error {
		if day < p.Day || (sinCost != 0 && !p.FinalCleared) {
			return errors.New("stale destiny day or locked sins")
		}
		if p.Day != day {
			p.Day, p.Paid = day, 0
		}
		if p.Paid&(1<<stage) != 0 {
			return nil
		}
		p.Paid |= 1 << stage
		gain = min(destinyMaxAngel-p.Angel, points*(100+destinyBonus(sinCost))/100)
		p.Angel += gain
		chest = destinyChestBase + uint32(stage)
		rewards := []MailAttachment{{Template: chest, Count: 1, Kind: "[booster]"}}
		if stage == 4 {
			p.FinalCleared = true
			if !p.AuraPaid && sinCost >= 60000 {
				p.AuraPaid = true
				rewards = append(rewards, MailAttachment{Template: 490023517, Count: 1, Kind: "[booster]"})
			}
		}
		if relicBoss {
			var available []int
			for i := range destinyRelicCount {
				if p.RelicMask&(1<<i) == 0 {
					available = append(available, i)
				}
			}
			if len(available) != 0 {
				index := available[rand.IntN(len(available))]
				p.RelicMask |= 1 << index
				rewards = append(rewards, MailAttachment{Template: 490023189 + uint32(index), Count: 1, Kind: "[material]"})
			}
		}
		if p.Chapters < 6 && p.StoryWeek < week {
			p.Chapters++
			p.StoryWeek = week
		}
		if p.Chapters == 6 && !p.BookPaid {
			p.BookPaid = true
			rewards = append(rewards, MailAttachment{Template: 490023497, Count: 1, StackLimit: 1, Kind: "[waste]"})
		}
		for _, reward := range rewards {
			if err := mailDestinyReward(ctx, tx, account, role, now.Unix(), day, reward); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return profile, 0, 0, err
	}
	return profile, gain, chest, nil
}
