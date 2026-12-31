package characters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"dnflocal/internal/catalog"
)

// Key = event day (Dec 10 is day zero) * 100 + session * 10 + round.
// Match is zero-based within the round. Player is the script NPC ID.
type ChampionshipVote567 struct {
	Key, Match, Player int
	Count              uint32
	Role               int64
}

const ChampionshipVoteLimit567 = 1000

var (
	ErrChampionshipLimit567    = errors.New("championship vote limit reached")
	ErrChampionshipConflict567 = errors.New("conflicting or settled championship vote")
)

func (s *Store) OpenChampionship567(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS championship_votes567 (
 account TEXT NOT NULL, round_key INTEGER NOT NULL, match_index INTEGER NOT NULL,
 player INTEGER NOT NULL, character_id INTEGER NOT NULL, quantity INTEGER NOT NULL,
 receipt TEXT NOT NULL, settled INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(account,round_key,receipt))`)
	return err
}

// The session validates the clock and bracket, and supplies a connection-scoped
// receipt. Record each accepted click together with the ticket debit. A replay
// must never reapply an old inventory delta after a new purchase or another vote.
func (s *Store) CastChampionshipVote567(ctx context.Context, v ChampionshipVote567, receipt string) ([]Item, bool, error) {
	if v.Role <= 0 || v.Key < 0 || v.Key/100 >= 28 || v.Key%100/10 > 2 || v.Key%10 > 3 ||
		v.Match < 0 || v.Match >= 8>>(v.Key%10) || v.Player < 1 || v.Player > 16 ||
		v.Count == 0 || strings.TrimSpace(receipt) == "" || len(receipt) > 256 {
		return nil, false, fmt.Errorf("invalid championship vote")
	}
	if v.Count > ChampionshipVoteLimit567 {
		return nil, false, ErrChampionshipLimit567
	}
	if err := s.OpenChampionship567(ctx); err != nil {
		return nil, false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()
	account, err := accountForCera(ctx, tx, v.Role)
	if err != nil {
		return nil, false, err
	}
	var prior ChampionshipVote567
	prior.Key = v.Key
	err = tx.QueryRowContext(ctx, `SELECT match_index,player,quantity,character_id FROM championship_votes567
 WHERE account=? AND round_key=? AND receipt=?`, account, v.Key, receipt).Scan(&prior.Match, &prior.Player, &prior.Count, &prior.Role)
	if err == nil {
		if prior != v {
			return nil, false, ErrChampionshipConflict567
		}
		return nil, true, nil
	}
	if err != sql.ErrNoRows {
		return nil, false, err
	}
	var total uint32
	var conflict bool
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN player=? THEN quantity ELSE 0 END),0),
 COALESCE(MAX((match_index=? AND player<>?) OR (player=? AND match_index<>?) OR settled<>0),0)
 FROM championship_votes567 WHERE account=? AND round_key=?`,
		v.Player, v.Match, v.Player, v.Player, v.Match, account, v.Key).Scan(&total, &conflict)
	if err != nil {
		return nil, false, err
	}
	if conflict {
		return nil, false, ErrChampionshipConflict567
	}
	if total > ChampionshipVoteLimit567-v.Count {
		return nil, false, ErrChampionshipLimit567
	}
	changed, err := planDungeonMaterials(ctx, tx, v.Role, []DungeonEntryCost{{
		Amount: v.Count, Alternatives: []DungeonEntryMaterial{{Template: catalog.ChampionshipTicket567, Name: "阿拉德争霸赛助威券"}},
	}}, true)
	if _, denied := err.(*DungeonEntryDenied); denied {
		return nil, false, ErrInsufficientStack
	}
	if err != nil {
		return nil, false, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO championship_votes567(account,round_key,match_index,player,character_id,quantity,receipt)
 VALUES(?,?,?,?,?,?,?)`, account, v.Key, v.Match, v.Player, v.Role, v.Count, receipt)
	if err != nil {
		return nil, false, err
	}
	if err = tx.Commit(); err != nil {
		return nil, false, err
	}
	return changed, false, nil
}

// A single account can contribute from several characters. Keep the owners
// separate for settlement, but include every owner in the account's board.
func (s *Store) ChampionshipVotes567(ctx context.Context, role int64, day int) ([]ChampionshipVote567, error) {
	if day < 0 || day >= 28 || role <= 0 {
		return nil, fmt.Errorf("invalid championship history")
	}
	if err := s.OpenChampionship567(ctx); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	account, err := accountForCera(ctx, tx, role)
	if err != nil {
		return nil, err
	}
	return readChampionshipVotes567(ctx, tx, account, day*100, (day+1)*100, false)
}

func readChampionshipVotes567(ctx context.Context, tx *sql.Tx, account string, lo, hi int, pending bool) ([]ChampionshipVote567, error) {
	rows, err := tx.QueryContext(ctx, `SELECT round_key,match_index,player,character_id,SUM(quantity)
 FROM championship_votes567 WHERE account=? AND round_key>=? AND round_key<? AND (NOT ? OR settled=0)
 GROUP BY round_key,match_index,player,character_id ORDER BY round_key,match_index,player,character_id`, account, lo, hi, pending)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var votes []ChampionshipVote567
	for rows.Next() {
		var v ChampionshipVote567
		if err := rows.Scan(&v.Key, &v.Match, &v.Player, &v.Role, &v.Count); err != nil {
			return nil, err
		}
		votes = append(votes, v)
	}
	return votes, rows.Err()
}

// Settle each round independently. A full mailbox leaves the entire affected
// round pending without blocking delivery of a large backlog on later logins.
func (s *Store) SettleChampionship567(ctx context.Context, role int64, now time.Time, winner func(ChampionshipVote567) (int, error)) (int, error) {
	if role <= 0 || now.Unix() <= 0 || winner == nil {
		return 0, fmt.Errorf("invalid championship settlement")
	}
	if err := s.OpenChampionship567(ctx); err != nil {
		return 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT v.round_key FROM championship_votes567 v
 JOIN characters c ON c.account=v.account WHERE c.id=? AND v.settled=0 ORDER BY v.round_key`, role)
	if err != nil {
		return 0, err
	}
	var keys []int
	for rows.Next() {
		var key int
		if err = rows.Scan(&key); err != nil {
			rows.Close()
			return 0, err
		}
		keys = append(keys, key)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return 0, err
	}
	if len(keys) == 0 {
		return 0, nil
	}
	if err = s.OpenMail(ctx); err != nil {
		return 0, err
	}
	total := 0
	for _, key := range keys {
		n, err := s.settleChampionshipRound567(ctx, role, key, now, winner)
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

func (s *Store) settleChampionshipRound567(ctx context.Context, role int64, key int, now time.Time, winner func(ChampionshipVote567) (int, error)) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	account, err := accountForCera(ctx, tx, role)
	if err != nil {
		return 0, err
	}
	votes, err := readChampionshipVotes567(ctx, tx, account, key, key+1, true)
	if err != nil || len(votes) == 0 {
		return 0, err
	}
	// No opposing account pool exists locally. Return only each winning
	// character's own tickets. Pool the losses before applying the script's
	// ten-to-one conversion to avoid rounding once per click or character.
	refunds := make(map[int64]uint32)
	var fireworkRecipient int64
	var lost uint32
	for _, v := range votes {
		won, err := winner(v)
		if err != nil || won == 0 {
			return 0, err
		}
		if won < 1 || won > 16 {
			return 0, fmt.Errorf("invalid championship winner %d", won)
		}
		if won == v.Player {
			refunds[v.Role] += v.Count
		} else {
			lost += v.Count
			if fireworkRecipient == 0 {
				fireworkRecipient = v.Role
			}
		}
	}
	mail := LocalAttendanceResult{LocalAttendanceState: LocalAttendanceState{Through: now.Unix()}}
	send := func(recipient int64, a MailAttachment) error {
		if !(CNMail{Attachment: a}).Supported() {
			return fmt.Errorf("unsupported championship reward %d", a.Template)
		}
		claim := attendanceClaim{key: fmt.Sprintf("championship567:%d:%d:%d", key, recipient, a.Template), title: "阿拉德争霸赛", items: []attendanceItem{{asset: a}}}
		return mail.deliver(ctx, tx, recipient, account, claim)
	}
	for _, id := range slices.Sorted(maps.Keys(refunds)) {
		if err = send(id, MailAttachment{Template: catalog.ChampionshipTicket567, Count: refunds[id], Kind: "[material]"}); err != nil {
			return 0, err
		}
	}
	sent := len(refunds)
	if n := lost / 10; n > 0 {
		if err = send(fireworkRecipient, MailAttachment{Template: 490044767, Count: n, Kind: "[random reward item]"}); err != nil {
			return 0, err
		}
		sent++
	}
	if _, err = tx.ExecContext(ctx, `UPDATE championship_votes567 SET settled=1 WHERE account=? AND round_key=? AND settled=0`, account, key); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return sent, nil
}
