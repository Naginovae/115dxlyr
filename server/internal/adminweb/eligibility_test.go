package adminweb

import "testing"

func TestExpandedMailEligibilityDoesNotEraseLifetimeRules(t *testing.T) {
	for _, v := range []Item{{Kind: "[weapon]", MailReason: "装备/时装附件领取协议尚未开放"}, {Kind: "[weapon avatar]", MailReason: "装备/时装附件领取协议尚未开放"}, {Kind: "[material]", Stackable: true, MailReason: "PVF未给出堆叠上限"}} {
		mailEligibility(&v)
		if v.MailReason != "" {
			t.Fatal(v)
		}
	}
	for _, v := range []Item{{Kind: "[weapon]", Expires: "2026-09-10 06:00:00"}, {Kind: "[etc]", Stackable: true, MailReason: "限时道具：实例有效期尚未适配"}, {Kind: "[creature]"}} {
		mailEligibility(&v)
		if v.MailReason == "" {
			t.Fatal("unsafe route silently opened", v)
		}
	}
}

func TestAdminCatalogMailLimitsAndReservedTemplates(t *testing.T) {
	s := &Server{PermanentItems: true}
	base := Item{ID: 12, Source: "test.stk", SHA: "hash", Kind: "[waste]", Stackable: true, Expires: "2000-01-01", StackLimit: ^uint32(0)}
	active := base
	s.checkAttachment(&active)
	if active.MailReason != "" || active.MaxCount != 2147483647 {
		t.Fatal("invalid permanent stack limit", active)
	}
	for _, edit := range []func(*Item){
		func(v *Item) { v.ID = 0 },
		func(v *Item) { v.ID = 2 },
		func(v *Item) { v.ID = ^uint32(0) },
		func(v *Item) { v.Source = "" },
		func(v *Item) { v.SHA = "" },
		func(v *Item) { v.Durability = 65536 },
		func(v *Item) { v.Kind = "[virtual]" },
	} {
		v := base
		edit(&v)
		s.checkAttachment(&v)
		if v.MaxCount != 0 || v.MailReason == "" {
			t.Fatalf("invalid item eligible for delivery %+v", v)
		}
	}
}
