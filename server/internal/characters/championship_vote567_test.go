package characters

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
)

func championshipTest567(t *testing.T) (*Store, int64, int64) {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "votes.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ctx := t.Context()
	if err := s.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenMail(ctx); err != nil {
		t.Fatal(err)
	}
	create := func(name string) int64 {
		r, err := s.Create(ctx, name, 0, make([]byte, 12))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.db.ExecContext(ctx, "INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(?,130,?,1),(?,131,?,999)", r.ID, catalog.ChampionshipTicket567, r.ID, catalog.ChampionshipTicket567); err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	return s, create("助威测试甲"), create("助威测试乙")
}

func TestChampionshipVote567(t *testing.T) {
	s, a, b := championshipTest567(t)
	ctx := t.Context()
	v := ChampionshipVote567{Key: 2012, Match: 0, Player: 2, Count: 2, Role: a}
	change, replay, err := s.CastChampionshipVote567(ctx, v, "1")
	if err != nil || replay || len(change) != 2 || change[0].Slot != 130 || change[0].Quantity != 0 || change[1].Slot != 131 || change[1].Quantity != 998 {
		t.Fatalf("debit %+v %t %v", change, replay, err)
	}
	if change, replay, err = s.CastChampionshipVote567(ctx, v, "1"); err != nil || !replay || len(change) != 0 {
		t.Fatalf("replay %+v %t %v", change, replay, err)
	}
	v.Count = 1
	if _, _, err = s.CastChampionshipVote567(ctx, v, "1"); !errors.Is(err, ErrChampionshipConflict567) {
		t.Fatalf("conflicting receipt: %v", err)
	}
	if _, _, err = s.CastChampionshipVote567(ctx, v, "2"); err != nil {
		t.Fatal(err)
	}
	v.Count = 3
	other := v
	other.Role = b
	other.Player = 1
	if _, _, err = s.CastChampionshipVote567(ctx, other, "3"); !errors.Is(err, ErrChampionshipConflict567) {
		t.Fatalf("opposite vote: %v", err)
	}
	other.Player = 2
	other.Count = 997
	if _, _, err = s.CastChampionshipVote567(ctx, other, "3"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.CastChampionshipVote567(ctx, v, "4"); !errors.Is(err, ErrChampionshipLimit567) {
		t.Fatalf("account limit: %v", err)
	}
	if votes, err := s.ChampionshipVotes567(ctx, b, 20); err != nil || !slices.Equal(votes, []ChampionshipVote567{v, other}) {
		t.Fatalf("history %+v %v", votes, err)
	}
	if votes, err := s.ChampionshipVotes567(ctx, b, 21); err != nil || len(votes) != 0 {
		t.Fatalf("day: %+v %v", votes, err)
	}
	v.Key = 2013
	v.Count = 997
	if _, err = s.db.ExecContext(ctx, "CREATE TRIGGER noVote BEFORE INSERT ON championship_votes567 BEGIN SELECT RAISE(ABORT, 'forced'); END"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.CastChampionshipVote567(ctx, v, "4"); err == nil {
		t.Fatal("forced failure ignored")
	}
	if _, err = s.db.ExecContext(ctx, "DROP TRIGGER noVote"); err != nil {
		t.Fatal(err)
	}
	if changed, _, err := s.CastChampionshipVote567(ctx, v, "4"); err != nil || len(changed) != 1 || changed[0].Quantity != 0 {
		t.Fatalf("rollback %+v %v", changed, err)
	}
	v.Count = 1
	if _, _, err = s.CastChampionshipVote567(ctx, v, "5"); !errors.Is(err, ErrInsufficientStack) {
		t.Fatalf("no tickets: %v", err)
	}
}

func TestChampionshipVote567Settle(t *testing.T) {
	s, a, b := championshipTest567(t)
	ctx := t.Context()
	now := time.Now()
	votes := []ChampionshipVote567{
		{Key: 2010, Match: 0, Player: 2, Count: 3, Role: a},
		{Key: 2010, Match: 1, Player: 3, Count: 8, Role: b},
		{Key: 2010, Match: 2, Player: 5, Count: 9, Role: a},
		{Key: 2011, Match: 0, Player: 4, Count: 9, Role: b},
	}
	for i, v := range votes {
		if _, _, err := s.CastChampionshipVote567(ctx, v, string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	winner := func(v ChampionshipVote567) (int, error) {
		if v.Key == 2011 {
			return 2, nil
		}
		return v.Match*2 + 2, nil
	}
	if n, err := s.SettleChampionship567(ctx, a, now, func(ChampionshipVote567) (int, error) { return 0, nil }); err != nil || n != 0 {
		t.Fatalf("early settlement: %d %v", n, err)
	}
	if _, err := s.db.ExecContext(ctx, `WITH RECURSIVE entries(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM entries WHERE n<?)
	INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key)
	SELECT 0,?,'full','full',1,1,'full-'||n FROM entries`, v5QueueLimit, b); err != nil {
		t.Fatal(err)
	}
	if n, err := s.SettleChampionship567(ctx, b, now, winner); !errors.Is(err, ErrCNMailCapacity) || n != 0 {
		t.Fatalf("full: %d %v", n, err)
	}
	if mails, err := s.PendingCNMail(ctx, a, true); err != nil || len(mails) != 0 {
		t.Fatalf("partial payout: %+v %v", mails, err)
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM mail_text_v106 WHERE request_key LIKE 'full-%'"); err != nil {
		t.Fatal(err)
	}
	if n, err := s.SettleChampionship567(ctx, b, now, winner); err != nil || n != 2 {
		t.Fatalf("payout: %d %v", n, err)
	}
	for id, want := range map[int64]MailAttachment{a: {Template: catalog.ChampionshipTicket567, Kind: "[material]", Count: 3}, b: {Template: 490044767, Kind: "[random reward item]", Count: 1}} {
		mails, err := s.PendingCNMail(ctx, id, true)
		if err != nil || len(mails) != 1 || mails[0].Attachment != want {
			t.Fatalf("mail %d: %+v %v", id, mails, err)
		}
		if err = s.ClaimCNMail(ctx, id, []uint64{mails[0].ID}, true); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := s.SettleChampionship567(ctx, a, now, winner); err != nil || n != 0 {
		t.Fatalf("duplicate: %d %v", n, err)
	}
	if history, err := s.ChampionshipVotes567(ctx, a, 20); err != nil || !slices.Equal(history, votes) {
		t.Fatalf("history %+v %v", history, err)
	}
	if _, _, err := s.CastChampionshipVote567(ctx, votes[0], "late"); !errors.Is(err, ErrChampionshipConflict567) {
		t.Fatalf("late vote: %v", err)
	}
}

func TestChampionshipVote567OfflineSnapshot(t *testing.T) {
	source := os.Getenv("DNF_TEST_CHAMPIONSHIP_SNAPSHOT")
	if source == "" {
		t.Skip("optional offline snapshot")
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "snapshot.sqlite")
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	defer s.Close()
	v := ChampionshipVote567{Key: 2012, Match: 0, Player: 2, Count: 2, Role: 3}
	items, replay, err := s.CastChampionshipVote567(ctx, v, "first")
	if err != nil || replay || len(items) != 1 || items[0].Slot != 130 || items[0].Quantity != 0 {
		t.Fatalf("first click: %+v %t %v", items, replay, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, replay, err = s.CastChampionshipVote567(ctx, v, "first"); err != nil || !replay {
		t.Fatalf("replay %t %v", replay, err)
	}
	if history, err := s.ChampionshipVotes567(ctx, 3, 20); err != nil || !slices.Equal(history, []ChampionshipVote567{v}) {
		t.Fatalf("restart %+v %v", history, err)
	}
	v.Count = 1
	if _, _, err = s.CastChampionshipVote567(ctx, v, "next"); !errors.Is(err, ErrInsufficientStack) {
		t.Fatalf("second click: %v", err)
	}
}
