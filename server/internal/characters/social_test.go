package characters

import (
	"testing"
	"time"
)

func TestSocialFriendTransactions(t *testing.T) {
	s, a := openVaultStore(t, 264)
	ctx := t.Context()
	b, e := s.Create(ctx, "Friend", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	c, e := s.Create(ctx, "Other", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE characters SET account='other-account' WHERE id=?", c.ID); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenSocial(ctx); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	act := func(role, peer int64, op uint16, key string, data byte) error {
		return s.SocialFriendAction(ctx, role, peer, op, key, []byte{data}, now)
	}
	if act(a.ID, c.ID, 1431, "cross", 1) == nil {
		t.Fatal("cross account")
	}
	if e = act(a.ID, b.ID, 1431, "request", 1); e != nil {
		t.Fatal(e)
	}
	if e = act(a.ID, b.ID, 1431, "request", 1); e != nil {
		t.Fatal(e)
	}
	if act(a.ID, b.ID, 1431, "request", 2) == nil || act(a.ID, b.ID, 1432, "self", 1) == nil {
		t.Fatal("replay or self acceptance")
	}
	list, e := s.SocialFriends(ctx, b.ID, now)
	if e != nil || len(list) != 1 || list[0].Outgoing || list[0].Accepted {
		t.Fatal(list, e)
	}
	if e = act(b.ID, a.ID, 1432, "accept", 1); e != nil {
		t.Fatal(e)
	}
	list, e = s.SocialFriends(ctx, a.ID, now)
	if e != nil || len(list) != 1 || !list[0].Accepted {
		t.Fatal(list, e)
	}
	if e = act(b.ID, a.ID, 1433, "remove", 1); e != nil {
		t.Fatal(e)
	}
	list, e = s.SocialFriends(ctx, a.ID, now)
	if e != nil || len(list) != 0 {
		t.Fatal(list, e)
	}
	if e = act(a.ID, b.ID, 1431, "renew", 1); e != nil {
		t.Fatal(e)
	}
	list, e = s.SocialFriends(ctx, b.ID, now.Add(8*24*time.Hour))
	if e != nil || len(list) != 0 {
		t.Fatal(list, e)
	}
}
