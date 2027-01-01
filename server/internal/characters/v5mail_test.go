package characters

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestV5MailScriptsAndEquipment(t *testing.T) {
	file := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if file == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE for the V5 catalog integration test")
	}
	a, err := pvf.OpenScriptCache(file)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	lookup, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../cmd/rolebatch/gifts.json")
	if err != nil {
		t.Fatal(err)
	}
	var list []struct {
		V5Gift
		Kind string
	}
	if err = json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	var gifts []V5Gift
	want := map[uint32]uint32{}
	for _, row := range list {
		gifts = append(gifts, row.V5Gift)
		want[row.Template] = row.Count
	}
	if len(list) != 76 || len(want) != 76 {
		t.Fatalf("expected 76 catalog rows, got %d/%d", len(want), len(list))
	}
	for _, magic := range []bool{false, true} {
		attachments, err := ResolveV5Gifts(a, gifts, 13, magic)
		if err != nil || len(attachments) != 85 {
			t.Fatal(len(attachments), err)
		}
		s, role := cnMailStore(t)
		ctx := t.Context()
		if _, err = s.db.Exec("UPDATE characters SET level=115 WHERE id=?", role); err != nil {
			t.Fatal(err)
		}
		tx, err := s.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 3; i++ {
			if err = UnlockEquipmentSlotTx(ctx, tx, role, i); err != nil {
				tx.Rollback()
				t.Fatal(err)
			}
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if d, err := s.DeliverV5Gifts(ctx, role, "set", attachments); err != nil || d != (V5Delivery{Mail: 78, Auras: 1, Pets: 3, Artifacts: 3}) {
			t.Fatal(d, err)
		}
		pending, err := s.PendingCNMail(ctx, role, true)
		if err != nil || len(pending) != 78 {
			t.Fatal(len(pending), err)
		}
		var ids []uint64
		for _, m := range pending {
			ids = append(ids, m.ID)
		}
		if err = s.ClaimCNMail(ctx, role, ids[:12], true); err != nil {
			t.Fatal(err)
		}
		// This fixture starts as a normal character. The whole V5 set needs
		// more than its 32 unlocked equipment slots. Keep mail claim atomic.
		if err = s.ClaimCNMail(ctx, role, ids[12:], true); !errors.Is(err, ErrCNMailCapacity) {
			t.Fatal("unexpected V5 delivery into a base-size bag", err)
		}
		// Match v5UnlockSlots for a freshly created V5 character.
		if _, err = s.db.Exec("INSERT INTO inventory_expansion_v110(character_id,level) VALUES(?,3)", role); err != nil {
			t.Fatal(err)
		}
		if err = s.ClaimCNMail(ctx, role, ids[12:], true); err != nil {
			t.Fatal(err)
		}
		if n, err := s.SendV5Mail(ctx, role, "set", attachments); err != nil || n != 0 {
			t.Fatal("replay", n, err)
		}
		got, err := s.Items(ctx, role)
		if err != nil || len(got) != 85 {
			t.Fatal(len(got), err)
		}
		counts := map[uint32]uint32{}
		worn := map[uint16]uint32{}
		primers := map[uint32]uint16{100401607: 46, 100401606: 38, 100610079: 49}
		creatures := map[uint32]uint16{400991307: 0, 400991371: 1, 400990817: 2, 400970050: 320, 400960049: 321, 400950045: 322}
		keys := map[uint32]bool{}
		for _, it := range got {
			counts[it.Template] += max(1, it.Quantity)
			if slot, ok := creatures[it.Template]; ok {
				if it.Space != 7 || it.Slot != slot || it.Quantity != 0 {
					t.Fatal("creature on incorrect page", it)
				}
				if slot < 320 {
					pet := it.Creature
					if pet == nil || pet.Name == "" || pet.Level == 0 || pet.Satiety == 0 || pet.Key == 0 || keys[pet.Key] {
						t.Fatal("invalid pet identity", pet)
					}
					keys[pet.Key] = true
				} else if it.Creature != nil {
					t.Fatal("artifact has creature identity", it)
				}
				continue
			}
			if it.Quantity != 0 {
				continue
			}
			def, ok := lookup.Item(it.Template)
			if !ok {
				t.Fatal("missing equipment", it.Template)
			}
			if def.Kind == "[aurora avatar]" {
				if it.Space != 1 {
					t.Fatal("wrong avatar inventory", it)
				}
				continue
			}
			if dst, ok := primers[it.Template]; ok {
				if _, err = s.SwapOathEquipment(ctx, role, it.Space, it.Slot, 3, dst, it.Template, 0, lookup.Item); err != nil {
					t.Fatal(it.Template, err)
				}
				primers[it.Template]++
			} else {
				dst := BodySlots[def.Kind]
				if dst == 0 || def.MinimumLevel > 115 {
					t.Fatal("cannot equip", it.Template)
				}
				if _, err = s.SwapEquipmentSlotsCN(ctx, role, it.Space, it.Slot, 3, dst, it.Template, worn[dst]); err != nil {
					t.Fatal(it.Template, err)
				}
				worn[dst] = it.Template
			}
		}
		for id, n := range want {
			if counts[id] != n {
				t.Fatalf("template %d: got %d want %d", id, counts[id], n)
			}
		}
		got, err = s.Items(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		option := byte(3)
		if magic {
			option = 4
		}
		amplified, equipped := 0, 0
		for _, it := range got {
			if it.Space == 1 {
				if len(it.State) != 212 || binary.LittleEndian.Uint32(it.State[2:]) != it.Template || binary.LittleEndian.Uint16(it.State[11:]) != it.Durability || it.State[10] != 0 || it.State[19] != 0 {
					t.Fatal("avatar state not preserved", it.Template)
				}
				continue
			}
			if len(it.State) == 0 || it.Space == 7 {
				continue
			}
			if len(it.State) != 212 || it.State[10] != 13 || it.State[19] != option || binary.LittleEndian.Uint16(it.State[20:]) == 0 || binary.LittleEndian.Uint32(it.State[2:]) != it.Template {
				t.Fatal("lost amplification", it)
			}
			amplified++
			if it.Space == 3 {
				equipped++
			}
		}
		if amplified != 22 || equipped != 11 || primers[100401606] != 46 || primers[100401607] != 49 || primers[100610079] != 50 {
			t.Fatal(amplified, equipped, primers)
		}
	}
}

func TestV5MailCreatureRollbackAndReplay(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	set := []MailAttachment{
		{Template: 10415191, Count: 1, Kind: "[material]"},
		{Template: 401590491, Count: 1, Equipment: true, Kind: "[aurora avatar]", Avatar: true, Space: 1},
		{Template: 400991307, Count: 1, Equipment: true, Kind: "[creature]", Space: 7},
		{Template: 400970050, Count: 1, Equipment: true, Kind: "[artifact green]", Space: 7},
	}
	if _, err := s.db.Exec("CREATE TRIGGER deny_artifact BEFORE INSERT ON items WHEN NEW.space=7 AND NEW.slot>=320 BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	if d, err := s.DeliverV5Gifts(ctx, role, "rollback", set); err == nil || d != (V5Delivery{}) {
		t.Fatal("accepted partial delivery", d, err)
	}
	if items, err := s.Items(ctx, role); err != nil || len(items) != 0 {
		t.Fatal("items written on rollback", items, err)
	}
	if mails, err := s.PendingCNMail(ctx, role, true); err != nil || len(mails) != 0 {
		t.Fatal("mail written on rollback", mails, err)
	}
	if _, err := s.db.Exec("DROP TRIGGER deny_artifact"); err != nil {
		t.Fatal(err)
	}
	if d, err := s.DeliverV5Gifts(ctx, role, "rollback", set); err != nil || d != (V5Delivery{Mail: 1, Auras: 1, Pets: 1, Artifacts: 1}) {
		t.Fatal("failed retry", d, err)
	}
	if d, err := s.DeliverV5Gifts(ctx, role, "rollback", set); err != nil || d != (V5Delivery{}) {
		t.Fatal("replay", d, err)
	}
	if items, err := s.Items(ctx, role); err != nil || len(items) != 3 {
		t.Fatal("direct items duplicated", items, err)
	}
}

func TestV5MailRollbackLegacyAndReplay(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	gear := MailAttachment{Template: 100051282, Count: 1, Equipment: true, Kind: "[coat]", Durability: 60, AmplifyLevel: 31, AmplifyType: 3, AmplifyValue: 7}
	aura := MailAttachment{Template: 401590491, Count: 1, Equipment: true, Kind: "[aurora avatar]", Avatar: true, Space: 1}
	set := []MailAttachment{gear, aura}
	if n, err := s.SendV5Mail(ctx, role, "set", set); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if _, err := s.SendV5Mail(ctx, role, "set", set[:1]); err == nil {
		t.Fatal("same batch, different payload accepted")
	}
	pending, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(pending) != 1 || pending[0].Attachment != gear {
		t.Fatal(pending, err)
	}
	ids := []uint64{pending[0].ID}
	if _, err = s.db.Exec("CREATE TRIGGER fail_growth BEFORE INSERT ON item_growth BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	if err = s.ClaimCNMail(ctx, role, ids, true); err == nil {
		t.Fatal("growth failure ignored")
	}
	if _, err = s.db.Exec("DROP TRIGGER fail_growth"); err != nil {
		t.Fatal(err)
	}
	if err = s.ClaimMailAssets(ctx, role, ids); err != nil {
		t.Fatal("retry via legacy claim", err)
	}
	items, err := s.Items(ctx, role)
	if err != nil || len(items) != 2 {
		t.Fatal(items, err)
	}
	for _, it := range items {
		if it.Template == gear.Template && (len(it.State) != 212 || it.State[10] != 31 || it.State[19] != 3) {
			t.Fatal(it)
		}
	}
	for _, a := range []MailAttachment{
		{Template: 400991307, Count: 1, Equipment: true, Kind: "[creature]"},
		{Template: 400970050, Count: 1, Equipment: true, Kind: "[artifact green]"},
		{Template: 400991307, Count: 1, Space: 7, Equipment: true, Kind: "[artifact red]"},
		{Template: 400970050, Count: 1, Space: 7, Equipment: true, Kind: "[artifact blue]"},
		{Template: 400991307, Count: 2, Space: 7, Equipment: true, Kind: "[creature]"},
		{Template: 400991307, Count: 1, Space: 7, Equipment: true, Kind: "[creature]", AmplifyType: 3, AmplifyValue: 1},
		{Template: 400991307, Count: 1, Space: 7, Equipment: false, Kind: "[creature]"},
		{Template: 42, Count: 1, Equipment: true, Kind: "[coat]", AmplifyLevel: 32, AmplifyType: 3, AmplifyValue: 7},
		{Template: 43, Count: 1, Kind: "[material]", AmplifyLevel: 1, AmplifyType: 4, AmplifyValue: 5},
	} {
		if _, err = s.SendV5Mail(ctx, role, "bad", []MailAttachment{a}); err == nil {
			t.Fatal("accepted invalid attachment", a)
		}
	}
}

func TestV5PetsBypassEnvelopeCapacity(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	set := make([]MailAttachment, 255)
	for i := range set {
		set[i] = MailAttachment{Template: 10415191, Count: 1, Kind: "[material]"}
	}
	if n, err := s.SendV5Mail(ctx, role, "filled", set); err != nil || n != 255 {
		t.Fatal(n, err)
	}
	pet := []MailAttachment{{Template: 400991307, Count: 1, Equipment: true, Kind: "[creature]", Space: 7}}
	if d, err := s.DeliverV5Gifts(ctx, role, "pets", pet); err != nil || d != (V5Delivery{Pets: 1}) {
		t.Fatal(d, err)
	}
	if d, err := s.DeliverV5Gifts(ctx, role, "pets", pet); err != nil || d != (V5Delivery{}) {
		t.Fatal("replayed pet", d, err)
	}
	if items, err := s.Items(ctx, role); err != nil || len(items) != 1 || items[0].Template != pet[0].Template || items[0].Space != 7 {
		t.Fatal(items, err)
	}
}

func TestV5MailQueueAndPages(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	set := make([]MailAttachment, 128)
	for i := range set {
		set[i] = MailAttachment{Template: 10415191, Count: 1, Kind: "[material]"}
	}
	if n, err := s.SendV5Mail(ctx, role, "first", set); err != nil || n != 128 {
		t.Fatal(n, err)
	}
	if _, err := s.SendV5Mail(ctx, role, "second", set); !errors.Is(err, ErrCNMailCapacity) {
		t.Fatal("expected full queue", err)
	}
	for _, want := range []int{100, 28, 0} {
		mails, err := s.PendingCNMail(ctx, role, true)
		if err != nil || len(mails) != want {
			t.Fatal(len(mails), err)
		}
		if want == 0 {
			break
		}
		var ids []uint64
		for _, m := range mails {
			ids = append(ids, m.ID)
		}
		if err = s.ClaimCNMail(ctx, role, ids, true); err != nil {
			t.Fatal(err)
		}
	}
	if items, err := s.Items(ctx, role); err != nil || len(items) != 1 || items[0].Quantity != 128 {
		t.Fatal(items, err)
	}
}
