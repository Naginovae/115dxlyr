package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestDelezieVoucher567Protection(t *testing.T) {
	root := os.Getenv("DNF_TEST_CATALOG_DIR")
	if root == "" {
		t.Skip("real PVF required")
	}
	a, e := pvf.OpenScriptCache(filepath.Join(root, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	c, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	if !c.IsDelezieUpgradeVoucher567(490043205) || c.IsDelezieUpgradeVoucher567(51) {
		t.Fatal("incorrect real voucher recognition")
	}
	s, role := shopMedicineStore(t)
	it, e := s.GrantBagItem(t.Context(), role, "retained-delezie-voucher", 490043205, 5, 100, "[waste]")
	if e != nil {
		t.Fatal(e)
	}
	for _, op := range []uint16{44, 507} {
		for _, claim := range []uint32{0, 490043205, 51} {
			p := make([]byte, 16)
			if op == 507 {
				p = make([]byte, 80)
			}
			binary.LittleEndian.PutUint16(p, it.Slot)
			binary.LittleEndian.PutUint32(p[7:], claim)
			if yes, e := protectedDelezieVoucherUse567(s, role, c, op, p); e != nil || !yes {
				t.Fatalf("bypass opcode %d claim%d: %v %v", op, claim, yes, e)
			}
		}
	}
	if yes, e := protectedDelezieVoucherUse567(s, role, c, 44, shopMedicine44(8, 51)); e != nil || yes {
		t.Fatalf("ordinary item blocked: %v %v", yes, e)
	}
	items, e := s.Items(t.Context(), role)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range items {
		if v.Template == 490043205 && v.Quantity == 5 {
			return
		}
	}
	t.Fatal("protected tickets lost")
}
