package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func cutsceneEmoteSnapshotPackets567(state characters.CutsceneEmoteState567) ([]entryPacket, error) {
	var out []entryPacket
	for _, page := range []byte{1, 3} {
		p, e := cutsceneEmoteOwnedPacket567(state, page)
		if e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	for _, category := range []uint32{1, 3} {
		ids := state.Cutscenes[:]
		if category == 3 {
			ids = state.Emotes[:]
		}
		p, e := skinSelectedPacket567(category, ids, nil)
		if e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, nil
}
func cutsceneEmoteOwnedPacket567(state characters.CutsceneEmoteState567, page byte) (entryPacket, error) {
	if page == 1 {
		return skinOwnedPacket567(page, state.CutsceneCharacter, state.CutsceneAccount)
	}
	if page == 3 {
		return skinOwnedPacket567(page, state.EmoteCharacter, state.EmoteAccount)
	}
	return entryPacket{}, fmt.Errorf("unsupported awakening/emoticon page")
}

func cutsceneEmoteSelectPackets567(store *characters.Store, role int64, c *catalog.CutsceneEmoteCatalog567, p []byte) ([]entryPacket, error) {
	req, e := parseSkinSelect567(p)
	if e != nil {
		return nil, e
	}
	if req.Context != 0 || req.Category != 1 && req.Category != 3 || store == nil || c == nil {
		return nil, fmt.Errorf("unsupported awakening/emoticon selection")
	}
	state, e := store.SelectCutsceneEmote567(context.Background(), role, c, req.Category, req.IDs[:skinSelectWidth567(req.Category)])
	if e != nil {
		return nil, e
	}
	vals := state.Cutscenes[:]
	if req.Category == 3 {
		vals = state.Emotes[:]
	}
	selected, e := skinSelectedPacket567(req.Category, vals, nil)
	if e != nil {
		return nil, e
	}
	ack, e := skinSelectAck567(p)
	if e != nil {
		return nil, e
	}
	return []entryPacket{selected, ack}, nil
}

// Route only a real registration source, so other skin categories may use
// the same native C507 command without stealing one another's request.
func cutsceneEmoteRegistrationPackets567(store *characters.Store, role characters.Role, c *catalog.CutsceneEmoteCatalog567, tickets *catalog.UpgradeTicketCatalog, p []byte, seq uint16, town, raid bool) ([]entryPacket, bool, error) {
	if c == nil || tickets == nil || store == nil || len(p) < 11 {
		return nil, false, nil
	}
	le := binary.LittleEndian
	action := le.Uint32(p[7:])
	if action != 169 && action != 198 && action != 199 {
		return nil, false, nil
	}
	ctx := context.Background()
	digest := sha256.Sum256(p)
	key := fmt.Sprintf("cutscene-emote-register:%d:%d:%x", role.ID, seq, digest[:8])
	if saved, found, e := store.LookupItemUseReplay(ctx, role.ID, key, digest[:]); e == nil && found {
		return []entryPacket{{"skin_registration_replay", 1, 507, saved}}, true, nil
	}
	items, e := store.Items(ctx, role.ID)
	if e != nil {
		return nil, false, e
	}
	slot := le.Uint16(p)
	var def catalog.Item
	var found bool
	for _, item := range items {
		if item.Space == 0 && item.Slot == slot && item.Quantity > 0 {
			def, found = tickets.StackableDef(item.Template)
			break
		}
	}
	if !found || !c.IsRegistration(def.Source) {
		return nil, false, nil
	}
	fail := func(status uint16, e error) ([]entryPacket, bool, error) {
		b := make([]byte, 16)
		le.PutUint16(b[1:], status)
		copy(b[3:6], p[:3])
		copy(b[6:10], p[7:11])
		return []entryPacket{{"skin_registration_rejected", 1, 507, b}}, true, e
	}
	actual, _, e := parseSkinRegister567(p)
	if e != nil || actual != slot {
		return fail(1, fmt.Errorf("invalid native skin use"))
	}
	job, e := tickets.SelectionProfessionJob(role.Profession)
	if e != nil {
		return fail(1, e)
	}
	rule, e := c.Unlock(def, role.Level, job, permanentItems && tickets.Source.PermanentItems, town, raid)
	if e != nil {
		return fail(1, e)
	}
	ack, e := skinRegisterAck567(p)
	if e != nil {
		return fail(1, e)
	}
	state, replayed, e := store.RegisterCutsceneEmote567(ctx, c, characters.CutsceneEmoteRegistration567{
		Role: role.ID, Slot: slot, Rule: rule, Key: key, Hash: digest[:], Response: ack.Body, Now: time.Now(),
	})
	if e != nil {
		return fail(1, e)
	}
	if replayed {
		return []entryPacket{ack}, true, nil
	}
	owned, e := cutsceneEmoteOwnedPacket567(state, rule.Page)
	if e != nil {
		return nil, true, e
	}
	out := []entryPacket{owned, ack}
	latest, e := store.Items(ctx, role.ID)
	if e != nil {
		return out, true, e
	}
	gold, e := store.Gold(ctx, role.ID)
	if e != nil {
		return out, true, e
	}
	return append(out, entryPacket{"skin_registration_inventory", 0, 13, gamewire.MainInventorySnapshot(latest, gold)}), true, nil
}
