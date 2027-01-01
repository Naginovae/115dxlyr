package characters

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

type AvatarWorkshopRequest567 struct {
	DyeOrTicketSlot, AvatarSlot uint16
	DyeOrTicket, Avatar         uint32
}
type AvatarWorkshopResult567 struct {
	ItemID     int64
	Template   uint32
	Appearance [4]byte
	Slot       uint16
}

func avatarHasTag567(def catalog.Item, tag string) bool {
	for _, c := range def.Source.Cells {
		if c.Type == 3 && c.Text == tag {
			return true
		}
	}
	return false
}
func avatarAllowed567(def catalog.Item, role Role) bool {
	jobs := []string{"[swordman]", "[fighter]", "[gunner]", "[mage]", "[priest]", "[at gunner]", "[thief]", "[at fighter]", "[at mage]", "[demonic swordman]", "[creator mage]", "[at swordman]", "[knight]", "[demonic lancer]", "[at priest]", "[gun blader]", "[archer]", "[imperial knight]"}
	if int(role.Profession) >= len(jobs) || int32(role.Level) < def.MinimumLevel {
		return false
	}
	v := catalog.SectionTokens(def.Source, "[usable job]")
	if len(v) == 0 {
		return true
	}
	for _, x := range v {
		if x.Type == 6 && (x.Text == "[all]" || x.Text == jobs[role.Profession]) {
			return true
		}
	}
	return false
}
func avatarWorkshopTarget567(ctx context.Context, tx *sql.Tx, role Role, r AvatarWorkshopRequest567, lookup func(uint32) (catalog.Item, bool)) (AvatarWorkshopResult567, []byte, catalog.Item, error) {
	var out AvatarWorkshopResult567
	var state []byte
	def, ok := lookup(r.Avatar)
	if !ok || def.Stackable || !strings.HasSuffix(def.Kind, " avatar]") || !avatarAllowed567(def, role) || r.AvatarSlot >= 300 {
		return out, nil, def, fmt.Errorf("avatar source invalid")
	}
	out.Template = r.Avatar
	out.Slot = r.AvatarSlot
	e := tx.QueryRowContext(ctx, "SELECT i.id,g.state FROM items i LEFT JOIN item_growth g ON g.item_id=i.id WHERE i.character_id=? AND i.space=1 AND i.slot=? AND i.template=?", role.ID, r.AvatarSlot, r.Avatar).Scan(&out.ItemID, &state)
	if e != nil || len(state) != 212 || binary.LittleEndian.Uint32(state[2:]) != r.Avatar || state[96] != 0 || state[109] != 0 {
		return out, nil, def, fmt.Errorf("avatar ownership, state or lock invalid")
	}
	var old bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_character_item_appearance')").Scan(&old); e != nil {
		return out, nil, def, e
	}
	if old {
		var linked bool
		if e = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM legacy_character_item_appearance a JOIN items i ON i.id=? WHERE i.origin IN ('csharp-migration:'||a.base_instance,'csharp-migration:'||a.look_instance))`, out.ItemID).Scan(&linked); e != nil || linked {
			return out, nil, def, fmt.Errorf("linked clone avatar in use")
		}
	}
	return out, state, def, nil
}

// C490 and action66 responses have no current 567 evidence. Keep the
// native transaction backend disconnected until a verified adapter exists.
func (s *Store) DyeAvatar567(ctx context.Context, actor int64, r AvatarWorkshopRequest567, key string, lookup func(uint32) (catalog.Item, bool), transportReady bool) (AvatarWorkshopResult567, error) {
	var out AvatarWorkshopResult567
	if !transportReady || key == "" || len(key) > 140 || lookup == nil {
		return out, fmt.Errorf("avatar dye transport unavailable")
	}
	dye, ok := lookup(r.DyeOrTicket)
	if !ok || !dye.Stackable || dye.Kind != "[dye]" {
		return out, fmt.Errorf("dye item invalid")
	}
	ty, info := catalog.SectionTokens(dye.Source, "[dye type]"), catalog.SectionTokens(dye.Source, "[dye info]")
	if len(ty) != 1 || ty[0].Type != 0 || ty[0].Value != 1 || len(info) != 2 || info[0].Type != 0 || info[1].Type != 0 || info[0].Value < 0 || info[0].Value > 65535 || info[1].Value == 0 {
		return out, fmt.Errorf("dye PVF data invalid")
	}
	key = "avatar-dye:" + key
	b, _ := json.Marshal(r)
	h := sha256.Sum256(b)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, actor)
	if e != nil {
		return out, e
	}
	roles, e := explorerRoles(ctx, tx, a)
	if e != nil {
		return out, e
	}
	var role Role
	for _, v := range roles {
		if v.ID == actor {
			role = v
			break
		}
	}
	if !avatarAllowed567(dye, role) {
		return out, fmt.Errorf("dye profession or level")
	}
	if _, e = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS avatar_dye_567(item_id INTEGER PRIMARY KEY,appearance BLOB NOT NULL CHECK(length(appearance)=4)); CREATE TABLE IF NOT EXISTS avatar_workshop_receipt567(character_id INTEGER NOT NULL,operation TEXT NOT NULL,hash BLOB NOT NULL,result BLOB NOT NULL,PRIMARY KEY(character_id,operation));`); e != nil {
		return out, e
	}
	var hash, res []byte
	e = tx.QueryRowContext(ctx, "SELECT hash,result FROM avatar_workshop_receipt567 WHERE character_id=? AND operation=?", actor, key).Scan(&hash, &res)
	if e == nil {
		if string(hash) != string(h[:]) {
			return out, fmt.Errorf("avatar dye conflict")
		}
		e = json.Unmarshal(res, &out)
		return out, e
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	out, _, def, e := avatarWorkshopTarget567(ctx, tx, role, r, lookup)
	if e != nil {
		return out, e
	}
	enabled := catalog.SectionTokens(def.Source, "[enable dye]")
	if len(enabled) < 1 || enabled[0].Type != 0 || enabled[0].Value != 1 || avatarHasTag567(def, "[clone avatar]") {
		return out, fmt.Errorf("avatar dye is prohibited")
	}
	var aux []byte
	e = tx.QueryRowContext(ctx, "SELECT appearance FROM avatar_dye_567 WHERE item_id=?", out.ItemID).Scan(&aux)
	if e == nil {
		if len(aux) != 4 {
			return out, fmt.Errorf("invalid saved appearance")
		}
		copy(out.Appearance[:], aux)
	} else if e != sql.ErrNoRows {
		return out, e
	}
	binary.LittleEndian.PutUint16(out.Appearance[:], uint16(info[0].Value))
	// Only the logical separate appearance field changes; all 212 base bytes
	// and instance identity are conserved byte-for-byte.
	lo, hi, ok := StackableSlotRange(dye.Kind)
	if !ok || r.DyeOrTicketSlot < lo || r.DyeOrTicketSlot > hi {
		return out, fmt.Errorf("invalid dye bag slot")
	}
	if e = emblemWorkshopDebit(ctx, tx, actor, EmblemWorkshopSource{r.DyeOrTicketSlot, r.DyeOrTicket, 1}); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO avatar_dye_567 VALUES(?,?) ON CONFLICT(item_id) DO UPDATE SET appearance=excluded.appearance", out.ItemID, out.Appearance[:]); e != nil {
		return out, e
	}
	b, e = json.Marshal(out)
	if e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO avatar_workshop_receipt567 VALUES(?,?,?,?)", actor, key, h[:], b); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// Source-backed avatar disjoint: no guessed recast probabilities, only the
// current PVF grade rows and common output pools. Unknown 567 wire stays off.
func (s *Store) DisjointAvatar567(ctx context.Context, actor int64, slot uint16, id uint32, key string, rules *catalog.AvatarDisjointRules567, lookup func(uint32) (catalog.Item, bool), roll emblemRoll567, transportReady bool) (EmblemWorkshopResult, error) {
	var out EmblemWorkshopResult
	if !transportReady || key == "" || len(key) > 140 || lookup == nil || rules == nil {
		return out, fmt.Errorf("avatar disjoint transport unavailable")
	}
	key = "avatar-disjoint:" + key
	b, _ := json.Marshal(EmblemWorkshopSource{slot, id, 1})
	h := sha256.Sum256(b)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	account, e := explorerAccount(ctx, tx, actor)
	if e != nil {
		return out, e
	}
	if v, ok, e := emblemWorkshopReplay(ctx, tx, actor, key, h[:]); e != nil || ok {
		return v, e
	}
	roles, e := explorerRoles(ctx, tx, account)
	if e != nil {
		return out, e
	}
	var role Role
	for _, v := range roles {
		if v.ID == actor {
			role = v
			break
		}
	}
	target, state, def, e := avatarWorkshopTarget567(ctx, tx, role, AvatarWorkshopRequest567{AvatarSlot: slot, Avatar: id}, lookup)
	if e != nil {
		return out, e
	}
	if e = checkAvatarDestructive567(ctx, tx, target.ItemID, state, def); e != nil {
		return out, e
	}
	g := catalog.SectionTokens(def.Source, "[grade]")
	if len(g) != 1 || g[0].Type != 0 {
		return out, fmt.Errorf("avatar grade absent")
	}
	rows := rules.Rolls[g[0].Value]
	if len(rows) == 0 || len(rows) > 64 {
		return out, fmt.Errorf("no avatar disjoint rule")
	}
	tiers := [5]int32{2, 3, 4, 7, 8}
	reward := map[uint32]uint32{}
	for _, row := range rows {
		v, e := emblemRollBound567(roll, 0, 100)
		if e != nil {
			return out, e
		}
		tier := int32(0)
		for j, w := range row {
			if v < int(w) {
				tier = tiers[j]
				break
			}
			v -= int(w)
		}
		pool := rules.Pools[tier]
		if len(pool) == 0 {
			return out, fmt.Errorf("no output pool")
		}
		idx, e := emblemRollBound567(roll, 0, len(pool))
		if e != nil {
			return out, e
		}
		item := pool[idx]
		definition, ok := lookup(item)
		if !ok || definition.Kind != "[avatar emblem]" {
			return out, fmt.Errorf("invalid reward definition")
		}
		reward[item]++
	}
	var hasDye bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='avatar_dye_567')").Scan(&hasDye); e != nil {
		return out, e
	}
	if hasDye {
		if _, e = tx.ExecContext(ctx, "DELETE FROM avatar_dye_567 WHERE item_id=?", target.ItemID); e != nil {
			return out, e
		}
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM item_growth WHERE item_id=?", target.ItemID); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "DELETE FROM item_random_options WHERE item_id=?", target.ItemID); e != nil {
		return out, e
	}
	res, e := tx.ExecContext(ctx, "DELETE FROM items WHERE id=? AND character_id=? AND space=1 AND slot=?", target.ItemID, actor, slot)
	if e != nil {
		return out, e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return out, fmt.Errorf("avatar changed")
	}
	for item, count := range reward {
		out.Rewards = append(out.Rewards, EmblemWorkshopReward{item, count})
	}
	sort.Slice(out.Rewards, func(i, j int) bool { return out.Rewards[i].Item < out.Rewards[j].Item })
	for _, v := range out.Rewards {
		slot, e := emblemWorkshopRewardPlacement(ctx, tx, actor, v, lookup)
		if e != nil {
			return EmblemWorkshopResult{}, e
		}
		out.Slots = append(out.Slots, slot)
	}
	return out, emblemWorkshopCommit(ctx, tx, actor, key, h[:], out)
}

func checkAvatarDestructive567(ctx context.Context, tx *sql.Tx, targetID int64, state []byte, def catalog.Item) error {
	var e error
	if avatarHasTag567(def, "[impossible disjoint]") || state[13] != 0 || state[10]&0xe0 != 0 {
		return fmt.Errorf("protected avatar")
	}
	if expires := binary.LittleEndian.Uint32(state[56:60]); expires != 0 && expires != 0xffffffff {
		return fmt.Errorf("timed avatar disjoint not established")
	}
	for _, v := range catalog.SectionTokens(def.Source, "[impossible contents]") {
		if v.Text == "disjoint" || v.Text == "[disjoint]" {
			return fmt.Errorf("avatar disjoint forbidden")
		}
	}
	var old bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_character_item')").Scan(&old); e != nil {
		return e
	}
	if old {
		var sockets, fusion []byte
		e = tx.QueryRowContext(ctx, `SELECT l.sockets,l.fusion FROM legacy_character_item l JOIN items i ON i.origin='csharp-migration:'||l.instance_id WHERE i.id=?`, targetID).Scan(&sockets, &fusion)
		if e != nil && e != sql.ErrNoRows {
			return e
		}
		if len(fusion) != 0 || len(sockets) != 0 && len(sockets) != 30 {
			return fmt.Errorf("avatar attachment present")
		}
		for j := 2; j < len(sockets); j += 6 {
			if binary.LittleEndian.Uint32(sockets[j:j+4]) != 0 {
				return fmt.Errorf("avatar sockets occupied")
			}
		}
	}
	return nil
}

type AvatarRecastRequest567 struct {
	Mode    byte
	Sources []EmblemWorkshopSource
	Option  uint16
}

// Old self-repair rule: 6 high avatars or one rare avatar (5m gold).
// The 5% clone chance was intentional local policy, not a PVF probability.
func (s *Store) RecastAvatar567(ctx context.Context, actor int64, r AvatarRecastRequest567, key string, rules *catalog.AvatarRecastRules567, lookup func(uint32) (catalog.Item, bool), roll emblemRoll567, transportReady bool) (AvatarWorkshopResult567, error) {
	var out AvatarWorkshopResult567
	if !transportReady || key == "" || len(key) > 140 || lookup == nil || rules == nil || r.Mode > 1 || r.Option > 255 || r.Mode == 0 && len(r.Sources) != 6 || r.Mode == 1 && len(r.Sources) != 1 {
		return out, fmt.Errorf("avatar recast transport unavailable")
	}
	key = "avatar-recast:" + key
	b, _ := json.Marshal(r)
	h := sha256.Sum256(b)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	a, e := explorerAccount(ctx, tx, actor)
	if e != nil {
		return out, e
	}
	roles, e := explorerRoles(ctx, tx, a)
	if e != nil {
		return out, e
	}
	var role Role
	for _, v := range roles {
		if v.ID == actor {
			role = v
			break
		}
	}
	if _, e = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS avatar_dye_567(item_id INTEGER PRIMARY KEY,appearance BLOB NOT NULL CHECK(length(appearance)=4)); CREATE TABLE IF NOT EXISTS avatar_workshop_receipt567(character_id INTEGER NOT NULL,operation TEXT NOT NULL,hash BLOB NOT NULL,result BLOB NOT NULL,PRIMARY KEY(character_id,operation));`); e != nil {
		return out, e
	}
	var hash, resp []byte
	e = tx.QueryRowContext(ctx, "SELECT hash,result FROM avatar_workshop_receipt567 WHERE character_id=? AND operation=?", actor, key).Scan(&hash, &resp)
	if e == nil {
		if string(hash) != string(h[:]) {
			return out, fmt.Errorf("avatar recast replay conflict")
		}
		e = json.Unmarshal(resp, &out)
		return out, e
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	jobs := []string{"[swordman]", "[fighter]", "[gunner]", "[mage]", "[priest]", "[at gunner]", "[thief]", "[at fighter]", "[at mage]", "[demonic swordman]", "[creator mage]", "[at swordman]", "[knight]", "[demonic lancer]", "[at priest]", "[gun blader]", "[archer]", "[imperial knight]"}
	if int(role.Profession) >= len(jobs) {
		return out, fmt.Errorf("unknown job")
	}
	parts := rules.Jobs[jobs[role.Profession]]
	var part catalog.AvatarRecastPart567
	var kind string
	var ids []int64
	seen := map[uint16]bool{}
	for _, x := range r.Sources {
		if x.Count != 1 || seen[x.Slot] {
			return out, fmt.Errorf("duplicate avatar input")
		}
		seen[x.Slot] = true
		v, state, def, e := avatarWorkshopTarget567(ctx, tx, role, AvatarWorkshopRequest567{AvatarSlot: x.Slot, Avatar: x.Item}, lookup)
		if e != nil {
			return out, e
		}
		if e = checkAvatarDestructive567(ctx, tx, v.ItemID, state, def); e != nil {
			return out, e
		}
		p, ok := parts[def.Kind]
		if !ok || kind != "" && kind != def.Kind {
			return out, fmt.Errorf("avatar part mismatch")
		}
		kind, part = def.Kind, p
		grade := catalog.SectionTokens(def.Source, "[grade]")
		want := int32(2)
		if r.Mode == 1 {
			want = part.Grade
		}
		if len(grade) != 1 || grade[0].Value != want {
			return out, fmt.Errorf("avatar grade mismatch")
		}
		attach := catalog.SectionTokens(def.Source, "[attach type]")
		if len(attach) != 1 || attach[0].Text != "[free]" && attach[0].Text != "[avatar trade]" {
			return out, fmt.Errorf("avatar not tradable")
		}
		if r.Mode == 1 {
			for _, c := range catalog.SectionTokens(def.Source, "[item category]") {
				if c.Text == "clear avatar" {
					return out, fmt.Errorf("rare recast cannot consume clone")
				}
			}
		}
		ids = append(ids, v.ItemID)
	}
	if !part.Options[r.Option] || r.Mode == 1 && len(part.Alternatives) == 0 {
		return out, fmt.Errorf("invalid avatar recast option or pool")
	}
	result := part.Clone
	if len(part.Alternatives) > 0 {
		n, e := emblemRollBound567(roll, 0, 10000)
		if e != nil {
			return out, e
		}
		if n >= 500 {
			total := 0
			for _, v := range part.Alternatives {
				if v.Weight <= 0 || v.Weight > 2147483647-total {
					return out, fmt.Errorf("recast odds overflow")
				}
				total += v.Weight
			}
			n, e = emblemRollBound567(roll, 0, total)
			if e != nil {
				return out, e
			}
			for _, v := range part.Alternatives {
				if n < v.Weight {
					result = v.Item
					break
				}
				n -= v.Weight
			}
		}
	}
	if r.Mode == 1 {
		res, e := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold-5000000 WHERE character_id=? AND gold>=5000000", actor)
		if e != nil {
			return out, e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return out, fmt.Errorf("insufficient recast gold")
		}
	}
	for _, id := range ids {
		for _, table := range []string{"avatar_dye_567", "item_growth", "item_random_options"} {
			if _, e = tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE item_id=?", id); e != nil {
				return out, e
			}
		}
		res, e := tx.ExecContext(ctx, "DELETE FROM items WHERE id=? AND character_id=? AND space=1", id, actor)
		if e != nil {
			return out, e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return out, fmt.Errorf("avatar changed")
		}
	}
	newItem, e := placeAvatar(ctx, tx, actor, result, fmt.Sprintf("avatar-recast:%d:%s", actor, key))
	if e != nil {
		return out, e
	}
	if newItem.ID <= 0 || newItem.ID > int64(^uint32(0)) {
		return out, fmt.Errorf("avatar instance exceeds native response")
	}
	if _, e = tx.ExecContext(ctx, "UPDATE items SET durability=? WHERE id=?", r.Option, newItem.ID); e != nil {
		return out, e
	}
	// New avatar state follows current native option field; old instances
	// have been consumed only after attachment validation.
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint16(raw, newItem.Slot)
	binary.LittleEndian.PutUint32(raw[2:], newItem.Template)
	binary.LittleEndian.PutUint16(raw[11:], r.Option)
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_growth VALUES(?,?,?,'avatar-recast')", newItem.ID, actor, raw); e != nil {
		return out, e
	}
	out = AvatarWorkshopResult567{ItemID: newItem.ID, Template: newItem.Template, Slot: newItem.Slot}
	b, e = json.Marshal(out)
	if e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO avatar_workshop_receipt567 VALUES(?,?,?,?)", actor, key, h[:], b); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// Known action66 backend. This accepts only the actual source-backed
// deterministic conversion, not an arbitrary destination from the client.
func (s *Store) ConvertAvatar567(ctx context.Context, actor int64, r AvatarWorkshopRequest567, key string, a *pvf.Archive, gear *catalog.PVFEquipmentLookup, lookup func(uint32) (catalog.Item, bool), now time.Time, permanent, transportReady bool) (AvatarWorkshopResult567, error) {
	var out AvatarWorkshopResult567
	if !transportReady || key == "" || len(key) > 140 || lookup == nil || a == nil || gear == nil {
		return out, fmt.Errorf("avatar conversion transport unavailable")
	}
	ticket, ok := lookup(r.DyeOrTicket)
	if !ok || !ticket.Stackable || ticket.Kind != "[etc]" {
		return out, fmt.Errorf("avatar conversion ticket invalid")
	}
	if !permanent && avatarHasTag567(ticket, "[expiration date]") {
		return out, fmt.Errorf("timed conversion ticket requires verified expiry")
	}
	lo, hi, ok := StackableSlotRange(ticket.Kind)
	if !ok || r.DyeOrTicketSlot < lo || r.DyeOrTicketSlot > hi {
		return out, fmt.Errorf("invalid ticket slot")
	}
	key = "avatar-convert:" + key
	b, _ := json.Marshal(r)
	h := sha256.Sum256(b)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	acct, e := explorerAccount(ctx, tx, actor)
	if e != nil {
		return out, e
	}
	roles, e := explorerRoles(ctx, tx, acct)
	if e != nil {
		return out, e
	}
	var role Role
	for _, v := range roles {
		if v.ID == actor {
			role = v
			break
		}
	}
	if !avatarAllowed567(ticket, role) {
		return out, fmt.Errorf("ticket level/job")
	}
	if _, e = tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS avatar_dye_567(item_id INTEGER PRIMARY KEY,appearance BLOB NOT NULL CHECK(length(appearance)=4)); CREATE TABLE IF NOT EXISTS avatar_workshop_receipt567(character_id INTEGER NOT NULL,operation TEXT NOT NULL,hash BLOB NOT NULL,result BLOB NOT NULL,PRIMARY KEY(character_id,operation)); CREATE TABLE IF NOT EXISTS avatar_conversion_cooldown567(character_id INTEGER NOT NULL,ticket INTEGER NOT NULL,until_ms INTEGER NOT NULL,PRIMARY KEY(character_id,ticket));`); e != nil {
		return out, e
	}
	var hash, res []byte
	e = tx.QueryRowContext(ctx, "SELECT hash,result FROM avatar_workshop_receipt567 WHERE character_id=? AND operation=?", actor, key).Scan(&hash, &res)
	if e == nil {
		if string(hash) != string(h[:]) {
			return out, fmt.Errorf("conversion conflict")
		}
		e = json.Unmarshal(res, &out)
		return out, e
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	out, state, def, e := avatarWorkshopTarget567(ctx, tx, role, r, lookup)
	if e != nil {
		return out, e
	}
	dst, e := catalog.AvatarConversion567(a, gear, ticket, def)
	if e != nil || !avatarAllowed567(dst, role) {
		return out, fmt.Errorf("avatar conversion destination rejected: %v", e)
	}
	if !permanent {
		if expiry := binary.LittleEndian.Uint32(state[56:]); expiry != 0 && expiry != 0xffffffff && int64(expiry) <= now.Unix() {
			return out, fmt.Errorf("expired avatar")
		}
	}
	opt := binary.LittleEndian.Uint16(state[11:])
	options, e := gear.AvatarOptions(dst)
	if e != nil {
		return out, e
	}
	valid := false
	for _, v := range options {
		if v == opt {
			valid = true
		}
	}
	if !valid {
		return out, fmt.Errorf("replacement avatar option mismatch")
	}
	var until int64
	e = tx.QueryRowContext(ctx, "SELECT until_ms FROM avatar_conversion_cooldown567 WHERE character_id=? AND ticket=?", actor, ticket.ID).Scan(&until)
	if e != nil && e != sql.ErrNoRows {
		return out, e
	}
	if until > now.UnixMilli() {
		return out, fmt.Errorf("avatar conversion cooldown")
	}
	cooldown := catalog.SectionTokens(ticket.Source, "[cool time]")
	if len(cooldown) > 1 || len(cooldown) == 1 && (cooldown[0].Type != 0 || cooldown[0].Value < 0) {
		return out, fmt.Errorf("invalid conversion cooldown")
	}
	if e = emblemWorkshopDebit(ctx, tx, actor, EmblemWorkshopSource{r.DyeOrTicketSlot, r.DyeOrTicket, 1}); e != nil {
		return out, e
	}
	binary.LittleEndian.PutUint32(state[2:], dst.ID)
	binary.LittleEndian.PutUint32(state[56:], 0)
	if _, e = tx.ExecContext(ctx, "UPDATE item_growth SET state=?,updated_at=? WHERE item_id=?", state, now.UTC().Format(time.RFC3339Nano), out.ItemID); e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE items SET template=? WHERE id=? AND character_id=?", dst.ID, out.ItemID, actor); e != nil {
		return out, e
	}
	clear := false
	for _, v := range catalog.SectionTokens(dst.Source, "[item category]") {
		if v.Text == "clear avatar" {
			clear = true
		}
	}
	if clear {
		if _, e = tx.ExecContext(ctx, "DELETE FROM avatar_dye_567 WHERE item_id=?", out.ItemID); e != nil {
			return out, e
		}
	}
	if len(cooldown) == 1 && cooldown[0].Value > 0 {
		if _, e = tx.ExecContext(ctx, "INSERT INTO avatar_conversion_cooldown567 VALUES(?,?,?) ON CONFLICT(character_id,ticket) DO UPDATE SET until_ms=excluded.until_ms", actor, ticket.ID, now.UnixMilli()+int64(cooldown[0].Value)); e != nil {
			return out, e
		}
	}
	out.Template = dst.ID
	b, e = json.Marshal(out)
	if e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO avatar_workshop_receipt567 VALUES(?,?,?,?)", actor, key, h[:], b); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

func (s *Store) AvatarDyeAppearance567(ctx context.Context, role, itemID int64) ([]byte, error) {
	var b []byte
	var exists bool
	if e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='avatar_dye_567')").Scan(&exists); e != nil || !exists {
		return nil, e
	}
	e := s.db.QueryRowContext(ctx, "SELECT d.appearance FROM avatar_dye_567 d JOIN items i ON i.id=d.item_id WHERE i.id=? AND i.character_id=?", itemID, role).Scan(&b)
	if e == sql.ErrNoRows {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	if len(b) != 4 {
		return nil, fmt.Errorf("invalid avatar dye appearance")
	}
	return b, nil
}

func (s *Store) overlayAvatarDyes567(ctx context.Context, role int64, items []Item) error {
	var exists bool
	if e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='avatar_dye_567')").Scan(&exists); e != nil || !exists {
		return e
	}
	rows, e := s.db.QueryContext(ctx, "SELECT d.item_id,d.appearance FROM avatar_dye_567 d JOIN items i ON i.id=d.item_id WHERE i.character_id=?", role)
	if e != nil {
		return e
	}
	defer rows.Close()
	m := map[int64][]byte{}
	for rows.Next() {
		var id int64
		var b []byte
		if e = rows.Scan(&id, &b); e != nil {
			return e
		}
		if len(b) != 4 {
			return fmt.Errorf("invalid dye appearance")
		}
		m[id] = b
	}
	if e = rows.Err(); e != nil {
		return e
	}
	for i := range items {
		items[i].AvatarAux = m[items[i].ID]
	}
	return nil
}
