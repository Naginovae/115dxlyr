package characters

import (
	"bytes"
	"dnflocal/internal/catalog"
	"testing"
)

func TestSkillOptionsOnlyEvolutionAndMalformedRequests(t *testing.T) {
	body := make([]byte, 56)
	body[5] = 1
	copy(body[6:], emptySkillOptions().Evolution)
	copy(body[6:], []byte{9, 0, 1, 0, 0, 0, 1, 0})
	req, e := DecodeSkillPurchase(body)
	if e != nil || len(req.Changes) != 0 || req.Enhancement != nil || !bytes.Equal(req.Evolution, body[6:46]) {
		t.Fatalf("evolution only %v %v", req, e)
	}
	for _, i := range []int{0, 1, 2, 3, 4, 5, 55} {
		bad := bytes.Clone(body)
		bad[i] = 254
		if _, err := DecodeSkillPurchase(bad); err == nil {
			t.Fatalf("invalid field %d accepted", i)
		}
	}
	if _, err := DecodeSkillPurchase(body[:48]); err == nil {
		t.Fatal("truncated trailer accepted")
	}
	// Removing the underlying skill without submitting VP also frees the slot.
	reset, e := validateSkillChoices(req.Evolution, nil, 8, catalog.Profession{}, 1, 115, map[uint16]byte{}, false)
	if e != nil || !bytes.Equal(reset, emptySkillOptions().Evolution) {
		t.Fatalf("orphaned option: %x %v", reset, e)
	}
}

func TestSkillOptionsRejectUnawakened(t *testing.T) {
	db, e := Open(":memory:")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	tx, e := db.db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	request := SkillPurchase{Evolution: emptySkillOptions().Evolution}
	if e = db.applySkillOptions(ctx, tx, 1, request, catalog.Profession{}, 1, 115, 2, nil, "source"); e == nil {
		t.Fatal("second awakening should not enable VP")
	}
}
