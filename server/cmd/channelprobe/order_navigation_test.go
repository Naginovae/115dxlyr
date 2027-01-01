package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

func navigationSession(t *testing.T) (*tutorial.Session, *world.Session) {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	db, err := characters.Open(filepath.Join(t.TempDir(), "navigation.sqlite"), characters.Policy{InitialFatigue: 156})
	check(err)
	t.Cleanup(func() { db.Close() })
	check(db.OpenGameplay(ctx))
	check(db.OpenQuestsAndWallets(ctx))
	check(db.OpenMail(ctx))
	role, err := db.Create(ctx, "Gate", 0, make([]byte, 10))
	check(err)
	town := &world.Session{Store: db, Role: role, Position: characters.Position{Town: 241, Area: 1, X: 650, Y: 275}}
	s := &tutorial.Session{
		Run: "completed", Store: db, Role: role.ID, Actor: uint16(role.ID),
		Dungeon: catalog.Dungeon{ID: 100005014, EntryFatigue: 8}, FatigueLimit: 156,
		EntryCosts: []characters.DungeonEntryCost{{Amount: 2, Alternatives: []characters.DungeonEntryMaterial{{Template: 10362429, Name: "终末之启示"}}}},
		Normal:     true, Active: true, Loaded: true, Completed: true,
		Order: &catalog.OrderLootRoll{}, ResultPackets: []tutorial.Packet{{ID: 34}},
	}
	return s, town
}

func navigationIDs(t *testing.T, p []tutorial.Packet, want ...uint16) {
	t.Helper()
	var ids []uint16
	for _, v := range p {
		ids = append(ids, v.ID)
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("navigation packets %v, want %v", ids, want)
	}
}

func TestOrderNavigationValidation(t *testing.T) {
	const id = 100005014
	for _, b := range [][]byte{nil, {1, 0}, {1, 4, 0}, {2, 1, 0}, {1, 0, 2}, {1, 0, 0, 1}, append([]byte{1}, make([]byte, 16)...)} {
		if _, err := orderOption(72, b, id); err == nil {
			t.Fatalf("accepted CMD72 %x", b)
		}
	}
	for _, v := range []byte{0, 1, 2, 3, 5} {
		for n := 3; n <= 16; n++ {
			b := make([]byte, n)
			b[0], b[1], b[2] = 1, v, byte(n%2)
			if got, err := orderOption(72, b, id); err != nil || got != v {
				t.Fatalf("CMD72 %x: %d %v", b, got, err)
			}
		}
	}
	if _, err := orderOption(45, make([]byte, 127), id); err == nil {
		t.Fatal("short portal accepted")
	}
	if v, err := orderOption(45, make([]byte, 128), id); v != 0 || err != nil {
		t.Fatal("portal is not a retry", err)
	}
	s, town := navigationSession(t)
	s.ResultPackets = nil
	if _, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "test", 45, make([]byte, 128)); err == nil || !s.Active {
		t.Fatal("portal before settlement changed run")
	}
}

func TestOrderNavigationPreviewAndSelector(t *testing.T) {
	s, town := navigationSession(t)
	origin := town.Position
	ctx := t.Context()
	if _, err := s.Store.GrantBagItem(ctx, s.Role, "tickets", 10362429, 2, 999, "[material]"); err != nil {
		t.Fatal(err)
	}
	for _, option := range []byte{5, 5, 3, 1} {
		action, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "test", 72, []byte{1, option, 0})
		if err != nil || action.next != nil || action.town || action.gate != (option == 1) {
			t.Fatalf("option %d: %+v %v", option, action, err)
		}
		p := action.packets
		if option == 1 {
			navigationIDs(t, p, 72, 23, 24, 36, 3, 23, 26, 27, 3)
			if s.Active || s.Loaded || town.Position != origin || p[4].Body[3] != 0 || p[5].Body[6] != 0xff || p[8].Body[3] != 1 {
				t.Fatal("selector lost original placement or wrong state")
			}
		} else {
			navigationIDs(t, p, 72)
			if !s.Active || !s.Loaded {
				t.Fatal("preview ended run")
			}
		}
		if p[0].Kind != 1 || !bytes.Equal(p[0].Body, gamewire.OrderNavigation(option)) {
			t.Fatal("wrong acknowledgement")
		}
	}
	items, err := s.Store.Items(ctx, s.Role)
	if err != nil || len(items) != 1 || items[0].Quantity != 2 {
		t.Fatal("preview charged ticket", items, err)
	}
	if used, _, err := s.Store.FatigueState(ctx, s.Role); err != nil || used != 0 {
		t.Fatal("preview charged fatigue", used, err)
	}
	if _, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "test", 72, []byte{1, 0, 1}); err == nil {
		t.Fatal("stale retry accepted")
	}
}

func TestOrderNavigationRefusal(t *testing.T) {
	for _, cmd := range []uint16{72, 2062} {
		s, town := navigationSession(t)
		body := []byte{1, 5, 1}
		if cmd == 2062 {
			body = make([]byte, 48)
			body[0] = 0xfe
		}
		action, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "test", cmd, body)
		if err != nil || action.next != nil || !action.town || action.gate || s.Active {
			t.Fatalf("CMD%d: %+v %v", cmd, action, err)
		}
		p := action.packets
		if cmd == 2062 {
			if len(p) == 0 || p[0].ID != 2062 || p[0].Kind != 1 || !bytes.Equal(p[0].Body, make([]byte, 16)) {
				t.Fatal("missing crossing refusal")
			}
			p = p[1:]
		}
		navigationIDs(t, p, 488, 72, 23, 24, 36, 3)
		if !bytes.Equal(p[1].Body, gamewire.OrderNavigation(2)) || p[5].Body[3] != 0 {
			t.Fatal("missing town landing")
		}
	}
}

func TestOrderNavigationRecoveryScope(t *testing.T) {
	for _, mail := range []bool{false, true} {
		s, town := navigationSession(t)
		s.OrderMail = mail
		ctx := t.Context()
		reward := characters.MailAttachment{Template: 10362429, Count: 7, StackLimit: 999, Kind: "[material]"}
		for _, run := range []string{s.Run, "other"} {
			if err := s.Store.RecordOrderDrops(ctx, s.Role, run, 8192, []characters.MailAttachment{reward}); err != nil {
				t.Fatal(err)
			}
		}
		action, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "test", 72, []byte{1, 2, 0})
		if err != nil || !action.town || s.Active {
			t.Fatal("exit", action, err)
		}
		if mail {
			navigationIDs(t, action.packets, 72, 23, 24, 36, 3, 488)
			letters, err := s.Store.Mails(ctx, s.Role)
			if err != nil || len(letters) != 1 || len(letters[0].Assets.Items) != 1 || letters[0].Assets.Items[0].Count != 7 {
				t.Fatal("mail recovery", letters, err)
			}
		} else {
			navigationIDs(t, action.packets, 72, 23, 24, 36, 3, 13)
		}
		if p := recoverOrderPackets(s); len(p) != 0 {
			t.Fatal("duplicate recovery")
		}
		items, err := s.Store.Items(ctx, s.Role)
		if err != nil || mail && len(items) != 0 || !mail && (len(items) != 1 || items[0].Quantity != 7) {
			t.Fatal("bag recovery", items, err)
		}
		if _, err := s.Store.CollectOrderDrop(ctx, s.Role, "other", 8192); err != nil {
			t.Fatal("unrelated run consumed", err)
		}
	}
}

func TestOrderNavigationFullBag(t *testing.T) {
	s, town := navigationSession(t)
	ctx := t.Context()
	const capacity = 32 // unexpanded role
	for i := range capacity {
		if _, err := s.Store.GrantBagItem(ctx, s.Role, fmt.Sprint(i), uint32(9000+i), 1, 1, "[material]"); err != nil {
			t.Fatal(err)
		}
	}
	reward := characters.MailAttachment{Template: 10362429, Count: 7, StackLimit: 999, Kind: "[material]"}
	if err := s.Store.RecordOrderDrops(ctx, s.Role, s.Run, 8192, []characters.MailAttachment{reward}); err != nil {
		t.Fatal(err)
	}
	action, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "test", 72, []byte{1, 2, 1})
	if err != nil || !action.town || s.Active {
		t.Fatal("a full bag blocked the exit", err)
	}
	navigationIDs(t, action.packets, 72, 23, 24, 36, 3, 488)
	if _, err := s.Store.ConsumeStackable(ctx, s.Role, 121, 9000); err != nil {
		t.Fatal(err)
	}
	navigationIDs(t, recoverOrderPackets(s), 13)
	navigationIDs(t, recoverOrderPackets(s))
	items, err := s.Store.Items(ctx, s.Role)
	if err != nil || len(items) != capacity || items[0].Template != reward.Template || items[0].Quantity != reward.Count {
		t.Fatal("pending reward not restored exactly once", err)
	}
}

func TestOrderNavigationAbyssAbandonBeforeSettlement(t *testing.T) {
	for _, id := range []uint32{100005014, 100005067, 100005068} {
		s, town := navigationSession(t)
		s.Dungeon.ID = id
		s.Completed = false
		s.ResultPackets = nil
		origin := town.Position
		for _, opt := range []byte{0, 1, 5} {
			if _, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "test", 72, []byte{1, opt, 0}); err == nil || !s.Active {
				t.Fatalf("dungeon %d allowed option %d before settlement", id, opt)
			}
		}
		if _, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "test", 72, []byte{1, 2, 2}); err == nil || !s.Active {
			t.Fatal("malformed exit accepted")
		}
		reward := characters.MailAttachment{Template: 10362429, Count: 7, StackLimit: 999, Kind: "[material]"}
		if err := s.Store.RecordOrderDrops(t.Context(), s.Role, s.Run, 8192, []characters.MailAttachment{reward}); err != nil {
			t.Fatal(err)
		}
		tr, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "test", 72, []byte{1, 2, 0})
		if err != nil || !tr.town || tr.gate || tr.next != nil || s.Active || s.Completed || town.Position != origin {
			t.Fatalf("early exit %d: %+v %v", id, tr, err)
		}
		navigationIDs(t, tr.packets, 72, 23, 24, 36, 3, 13)
		if got, _, err := s.Store.FatigueState(t.Context(), s.Role); err != nil || got != 0 {
			t.Fatal("exit charged fatigue", got, err)
		}
		if _, err := orderResult(s, town, catalog.Dungeons{}, nil, nil, "test", 72, []byte{1, 2, 0}); err == nil {
			t.Fatal("duplicate exit accepted")
		}
		if len(recoverOrderPackets(s)) != 0 {
			t.Fatal("duplicate reward recovery")
		}
	}
}
