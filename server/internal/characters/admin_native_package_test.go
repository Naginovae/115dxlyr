package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestNativeGMAtomicMailAndSlots(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	second, e := s.Create(ctx, "PackageSecond", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	def := catalog.Item{ID: 400410181, Kind: "[odd]", Source: catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[mounting slot]"}, {Type: 6, Text: "[real]"}, {Type: 3, Text: "[usable job]"}, {Type: 6, Text: "[all]"}}}}
	s.EnableOddInventoryCompatibility(func(id uint32) (catalog.Item, bool) { return def, id == def.ID }, func(byte) string { return "[swordman]" })
	rs, e := s.AdminNativeRoles(ctx)
	if e != nil || len(rs) != 2 {
		t.Fatal(rs, e)
	}
	g := []catalog.GMPackageGift{{Template: 400330836, Kind: "[title name]", Pool: 40002, Index: 2, Skill: 1}, {Template: 400410181, Kind: "[odd]", OddType: 6, OddMax: 30}}
	plan := AdminNativePlan{Kind: "both"}
	for _, r := range rs {
		plan.Roles = append(plan.Roles, AdminNativeRolePlan{Role: r.Role, Name: r.Name, Profession: r.Profession, Growth: r.Growth, Items: g})
	}
	// Only second mailbox full: the first target must not receive any of
	// the planned items when all-or-nothing validation fails.
	for i := 0; i < 99; i++ {
		if _, e = s.AdminSendMail(ctx, fmt.Sprintf("test-fill-mail-%03d", i), second.ID, "GM", MailAssets{Gold: 1}); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = s.AdminSendNativePackage(ctx, "test-native-package-1", plan); e == nil {
		t.Fatal("full mail accepted")
	}
	m, e := s.PendingCNMail(ctx, role, true)
	if e != nil || len(m) != 0 {
		t.Fatal("partial delivery", m, e)
	}
	if _, e = s.db.Exec("UPDATE mail_text_v106 SET state=0 WHERE recipient_id=?", second.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AdminSendNativePackage(ctx, "test-native-package-1", plan); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AdminSendNativePackage(ctx, "test-native-package-1", plan); e != nil {
		t.Fatal(e)
	}
	for _, r := range rs {
		m, e := s.PendingCNMail(ctx, r.Role, true)
		if e != nil || len(m) != 2 {
			t.Fatal(len(m), e)
		}
		title := m[0].Attachment.EquipmentItem(0).State
		jade := m[1].Attachment.EquipmentItem(0).State
		if len(title) != 212 || binary.LittleEndian.Uint16(title[97:99]) != 40002 || title[99] != 2 || jade[128] != 6 || jade[132] != 30 {
			t.Fatal("native state corrupted")
		}
		if e = s.ClaimCNMail(ctx, r.Role, []uint64{m[0].ID, m[1].ID}, true); e != nil {
			t.Fatal(e)
		}
		rows, e := s.Items(ctx, r.Role)
		if e != nil || len(rows) != 2 {
			t.Fatal(rows, e)
		}
		seen := false
		for _, x := range rows {
			if x.Template == def.ID {
				seen = x.Space == 47 && x.State[128] == 6 && x.State[132] == 30
			}
		}
		if !seen {
			t.Fatal("jade misfiled")
		}
		if e = s.ClaimCNMail(ctx, r.Role, []uint64{m[1].ID}, true); e == nil {
			t.Fatal("duplicate claim")
		}
	}
	// Existing unrelated flags survive the three slot unlock.
	if _, e = s.EquipmentSlotFlags(ctx, role); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT OR REPLACE INTO character_equipment_slots VALUES(?,32)", role); e != nil {
		t.Fatal(e)
	}
	rs, e = s.AdminNativeRoles(ctx)
	if e != nil {
		t.Fatal(e)
	}
	slots := AdminNativePlan{Kind: "slots"}
	for _, r := range rs {
		slots.Roles = append(slots.Roles, AdminNativeRolePlan{Role: r.Role, Name: r.Name, Profession: r.Profession, Growth: r.Growth, SlotBefore: r.SlotFlags, SlotAfter: r.SlotFlags | 19})
	}
	if _, e = s.AdminSendNativePackage(ctx, "test-unlock-native-slots", slots); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AdminSendNativePackage(ctx, "test-unlock-native-slots", slots); e != nil {
		t.Fatal(e)
	}
	flags, e := s.EquipmentSlotFlags(ctx, role)
	if e != nil || flags != 51 {
		t.Fatal(flags, e)
	}
}
