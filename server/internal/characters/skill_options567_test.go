package characters

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
)

func TestSkillEnhancement567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	if dir == "" {
		t.Skip("requires the local CN starter and gameplay catalogs")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	q, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	src := q.Source.Checksum
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	check(err)
	g, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	check(err)
	p, err := starter.Profession(0)
	check(err)
	if !p.HasThirdEnhancement567(318, 3, 115) || p.HasThirdEnhancement567(318, 3, 79) ||
		p.HasThirdEnhancement567(318, 1, 115) || p.HasThirdEnhancement567(65535, 3, 115) {
		t.Fatal("invalid 56.7 skill qualification")
	}
	path := filepath.Join(t.TempDir(), "skill.sqlite")
	s, err := Open(path)
	check(err)
	defer func() { s.Close() }()
	options := make([]byte, 12)
	options[4], options[6] = 255, 3
	r, err := s.Create(ctx, "Skill", 0, options)
	check(err)
	r.Awakening, r.Level = 3, 115
	_, err = s.db.Exec("UPDATE characters SET awakening=3,level=115 WHERE id=?", r.ID)
	check(err)
	// C29 from 56.7.15 on 2026-12-30 at 14:45:13. The third choice
	// occupied slot zero, alongside two ordinary breakthroughs.
	body, err := hex.DecodeString("00000000013e010300000000510001000000001701010000000000b5013c3800")
	check(err)
	req, err := DecodeSkillPurchase(body)
	check(err)
	base := [2]map[uint16]byte{{318: 1, 81: 1, 279: 1}, {81: 1}}
	apply := func(v SkillPurchase) error {
		_, _, err := s.PurchaseSkills(ctx, r.ID, v, p, base, g)
		return err
	}
	read := func() [2]SkillOptions {
		t.Helper()
		v, err := s.LoadSkillOptions(ctx, r, src)
		check(err)
		return v
	}
	check(apply(req))
	empty := emptySkillOptions()
	if en := read()[0].Enhancement; !bytes.Equal(en[:7], empty.Enhancement[:7]) || !bytes.Equal(en[7:], req.Enhancement[7:]) {
		t.Fatalf("old profile changed: %x", en)
	}
	s.EnableSkillEnhancement567()
	check(apply(req))
	page := req
	page.Tree = 1
	if apply(page) == nil {
		t.Fatal("accepted skills not learned on this page")
	}
	page.Enhancement = bytes.Clone(empty.Enhancement)
	binary.LittleEndian.PutUint16(page.Enhancement, 81)
	page.Enhancement[6] = 0
	check(apply(page))
	check(s.Close())
	s, err = Open(path)
	check(err)
	s.EnableSkillEnhancement567()
	pages := read()
	if !bytes.Equal(pages[0].Enhancement, body[5:26]) || !bytes.Equal(pages[1].Enhancement, page.Enhancement) ||
		pages[0].Points != 5 || pages[1].Points != 5 || !bytes.Equal(pages[0].Evolution, empty.Evolution) {
		t.Fatalf("incorrect saved skill pages %+v", pages)
	}
	bad := SkillPurchase{Enhancement: bytes.Clone(req.Enhancement)}
	binary.LittleEndian.PutUint16(bad.Enhancement, 81)
	if apply(bad) == nil || !bytes.Equal(read()[0].Enhancement, req.Enhancement) {
		t.Fatal("repeated skill changed committed selections")
	}
	reset := SkillPurchase{Enhancement: bytes.Clone(req.Enhancement)}
	copy(reset.Enhancement[:7], empty.Enhancement[:7])
	check(apply(reset))
	pages = read()
	if !bytes.Equal(pages[0].Enhancement, reset.Enhancement) || !bytes.Equal(pages[1].Enhancement, page.Enhancement) {
		t.Fatal("clearing one slot changed other choices")
	}
}

func TestSkillEnhancement567EmptyAndEvolution(t *testing.T) {
	empty := emptySkillOptions()
	ev := bytes.Clone(empty.Evolution)
	ev[0] = 81
	got, err := validateSkillChoices(empty.Evolution, ev, 8, catalog.Profession{}, 3, 115, map[uint16]byte{81: 1}, true)
	if err != nil || !bytes.Equal(got, empty.Evolution) {
		t.Fatal("third choice leaked into evolution", got, err)
	}
	for _, marker := range []byte{0, 2} {
		en := bytes.Clone(empty.Enhancement)
		en[6] = marker
		got, err = validateSkillChoices(empty.Enhancement, en, 7, catalog.Profession{}, 3, 115, nil, true)
		if err != nil || !bytes.Equal(got, empty.Enhancement) {
			t.Fatal("mistook empty slot for breakthrough", got, err)
		}
	}
	en := bytes.Clone(empty.Enhancement)
	en[0], en[6] = 81, 0
	if _, err = validateSkillChoices(empty.Enhancement, en, 7, catalog.Profession{}, 3, 115, map[uint16]byte{81: 1}, true); err == nil {
		t.Fatal("accepted a missing skill script")
	}
	got, err = validateSkillChoices(en, nil, 7, catalog.Profession{}, 3, 115, nil, true)
	if err != nil || !bytes.Equal(got, empty.Enhancement) {
		t.Fatal("retained unlearned breakthrough", got, err)
	}
}
