package characters

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
	"math/big"
	"time"
)

type NPCFavorColor567 struct{ Slot, Value byte }
type NPCFavorRequest567 struct {
	Operation byte
	Npc       uint32
	Space     byte
	Slot      uint16
	Colors    []NPCFavorColor567
}
type NPCFavorState567 struct {
	Npc, Point uint32
	Day        int
	Count      byte
	Colors     [4]byte
}
type NPCFavorResult567 struct {
	Delta  uint16
	Total  uint32
	Replay bool
}

const npcFavorSchema567 = `CREATE TABLE IF NOT EXISTS npc_favor_state_567(character_id INTEGER NOT NULL REFERENCES characters(id),npc INTEGER NOT NULL,point INTEGER NOT NULL,day INTEGER NOT NULL,count INTEGER NOT NULL,colors BLOB NOT NULL CHECK(length(colors)=4),source TEXT NOT NULL,PRIMARY KEY(character_id,npc));CREATE TABLE IF NOT EXISTS npc_favor_seed_567(character_id INTEGER PRIMARY KEY,source TEXT NOT NULL);`

func (s *Store) npcFavorPrepare567(ctx context.Context, tx *sql.Tx, role int64, r catalog.NPCFavorRules567) (byte, error) {
	var level byte
	if r.Source == "" || r.DailyLimit == 0 || len(r.Leaders) == 0 {
		return 0, fmt.Errorf("missing favor source")
	}
	if e := tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&level); e != nil {
		return 0, e
	}
	if _, e := tx.ExecContext(ctx, npcFavorSchema567); e != nil {
		return 0, e
	}
	var src string
	e := tx.QueryRowContext(ctx, "SELECT source FROM npc_favor_seed_567 WHERE character_id=?", role).Scan(&src)
	if e == nil {
		if src != r.Source {
			return 0, fmt.Errorf("npc favor source changed")
		}
		return level, nil
	}
	if e != sql.ErrNoRows {
		return 0, e
	}
	var has bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_character_npc_favor')").Scan(&has); e != nil {
		return 0, e
	}
	if has {
		rows, e := tx.QueryContext(ctx, "SELECT npc_id,point,gift_day,daily_count,colors FROM legacy_character_npc_favor WHERE character_id=?", role)
		if e != nil {
			return 0, e
		}
		var data []NPCFavorState567
		for rows.Next() {
			var v NPCFavorState567
			var color []byte
			if e = rows.Scan(&v.Npc, &v.Point, &v.Day, &v.Count, &color); e != nil {
				rows.Close()
				return 0, e
			}
			if max := r.Leaders[v.Npc]; max != 0 {
				if v.Point > max || v.Count > r.DailyLimit || len(color) != 4 {
					rows.Close()
					return 0, fmt.Errorf("invalid legacy favor")
				}
				copy(v.Colors[:], color)
				data = append(data, v)
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return 0, e
		}
		for _, v := range data {
			if _, e = tx.ExecContext(ctx, "INSERT OR IGNORE INTO npc_favor_state_567(character_id,npc,point,day,count,colors,source) VALUES(?,?,?,?,?,?,?)", role, v.Npc, v.Point, v.Day, v.Count, v.Colors[:], r.Source); e != nil {
				return 0, e
			}
		}
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO npc_favor_seed_567(character_id,source) VALUES(?,?)", role, r.Source)
	return level, e
}
func (s *Store) NPCFavor567(ctx context.Context, role int64, r catalog.NPCFavorRules567) ([]NPCFavorState567, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if _, e = s.npcFavorPrepare567(ctx, tx, role, r); e != nil {
		return nil, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT npc,point,day,count,colors,source FROM npc_favor_state_567 WHERE character_id=? ORDER BY npc", role)
	if e != nil {
		return nil, e
	}
	var out []NPCFavorState567
	for rows.Next() {
		var v NPCFavorState567
		var raw []byte
		var src string
		if e = rows.Scan(&v.Npc, &v.Point, &v.Day, &v.Count, &raw, &src); e != nil {
			rows.Close()
			return nil, e
		}
		if src != r.Source || r.Leaders[v.Npc] == 0 || v.Point > r.Leaders[v.Npc] || len(raw) != 4 {
			rows.Close()
			return nil, fmt.Errorf("invalid saved NPC favor")
		}
		copy(v.Colors[:], raw)
		out = append(out, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	return out, tx.Commit()
}
func (s *Store) ApplyNPCFavor567(ctx context.Context, role int64, r catalog.NPCFavorRules567, req NPCFavorRequest567, key string, identity []byte, now time.Time, lookup func(uint32) (catalog.Item, bool)) (NPCFavorResult567, error) {
	var out NPCFavorResult567
	if key == "" || len(identity) == 0 || lookup == nil || req.Operation != 0 && req.Operation != 1 && req.Operation != 2 {
		return out, fmt.Errorf("invalid NPC operation")
	}
	leader, ok := r.Recipient(req.Npc, req.Operation == 1)
	if !ok {
		return out, fmt.Errorf("invalid current NPC recipient")
	}
	h := sha256.Sum256(identity)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	lv, e := s.npcFavorPrepare567(ctx, tx, role, r)
	if e != nil {
		return out, e
	}
	if lv < r.MinimumLevel {
		return out, fmt.Errorf("NPC favor level restriction")
	}
	var oldHash, reply []byte
	e = tx.QueryRowContext(ctx, "SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?", role, key).Scan(&oldHash, &reply)
	if e == nil {
		if !bytes.Equal(h[:], oldHash) || len(reply) != 6 {
			return out, fmt.Errorf("favor replay conflict")
		}
		out.Delta = binary.LittleEndian.Uint16(reply)
		out.Total = binary.LittleEndian.Uint32(reply[2:])
		out.Replay = true
		return out, tx.Commit()
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	v := NPCFavorState567{Npc: leader}
	var color []byte
	var src string
	e = tx.QueryRowContext(ctx, "SELECT point,day,count,colors,source FROM npc_favor_state_567 WHERE character_id=? AND npc=?", role, leader).Scan(&v.Point, &v.Day, &v.Count, &color, &src)
	if e == nil {
		if src != r.Source || len(color) != 4 || v.Point > r.Leaders[leader] || v.Count > r.DailyLimit {
			return out, fmt.Errorf("invalid current favor")
		}
		copy(v.Colors[:], color)
	} else if e != sql.ErrNoRows {
		return out, e
	}
	local := now.In(time.FixedZone("CST", 8*3600))
	day := local.Year()*10000 + int(local.Month())*100 + local.Day()
	if v.Day > day {
		return out, fmt.Errorf("NPC gift clock moved backwards")
	}
	if day != v.Day {
		v.Day = day
		v.Count = 0
	}
	cap := r.Leaders[leader]
	if req.Operation == 1 {
		if v.Point < cap || len(req.Colors) < 1 || len(req.Colors) > 4 {
			return out, fmt.Errorf("NPC dye locked")
		}
		seen := map[byte]bool{}
		for _, c := range req.Colors {
			if c.Slot > 4 || seen[c.Slot] || c.Slot == 4 && c.Value != 0 || !r.Colors[c.Value] {
				return out, fmt.Errorf("invalid NPC palette")
			}
			seen[c.Slot] = true
			if c.Slot == 4 {
				v.Colors = [4]byte{}
			} else {
				v.Colors[c.Slot] = c.Value
			}
		}
	} else {
		if v.Count >= r.DailyLimit || v.Point >= cap {
			return out, fmt.Errorf("NPC favor gift limit")
		}
		var template, quantity uint32
		shared := req.Operation == 0 && req.Space == 36
		if shared {
			if req.Slot < 363 || int(req.Slot-363) >= len(catalog.SharedMaterialIDs) {
				return out, fmt.Errorf("invalid shared favor slot")
			}
			template = catalog.SharedMaterialIDs[req.Slot-363]
		} else if req.Operation == 2 && req.Space == 0 {
			if e = tx.QueryRowContext(ctx, "SELECT template,quantity FROM stackable_items WHERE character_id=? AND slot=?", role, req.Slot).Scan(&template, &quantity); e != nil {
				return out, e
			}
		} else {
			return out, fmt.Errorf("invalid favor gift address")
		}
		def, ok := lookup(template)
		gift, allowed := r.Quote(leader, template)
		if !ok || !def.Stackable || !allowed || !shared && quantity < gift.Count {
			return out, fmt.Errorf("invalid or insufficient gift")
		}
		rnd, e := rand.Int(rand.Reader, big.NewInt(int64(gift.Max-gift.Min)+1))
		if e != nil {
			return out, e
		}
		out.Delta = uint16(min(uint32(gift.Min)+uint32(rnd.Int64()), cap-v.Point))
		if shared {
			_, active, e := sharedMaterialDelta(ctx, tx, role, template, -int64(gift.Count))
			if e != nil || !active {
				return out, fmt.Errorf("shared gift unavailable: %v", e)
			}
		} else {
			quantity -= gift.Count
			if quantity == 0 {
				_, e = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?", role, req.Slot, template)
			} else {
				_, e = tx.ExecContext(ctx, "UPDATE stackable_items SET quantity=? WHERE character_id=? AND slot=? AND template=?", quantity, role, req.Slot, template)
			}
			if e != nil {
				return out, e
			}
		}
		v.Point += uint32(out.Delta)
		v.Count++
	}
	out.Total = v.Point
	if _, e = tx.ExecContext(ctx, `INSERT INTO npc_favor_state_567(character_id,npc,point,day,count,colors,source) VALUES(?,?,?,?,?,?,?) ON CONFLICT(character_id,npc) DO UPDATE SET point=excluded.point,day=excluded.day,count=excluded.count,colors=excluded.colors WHERE npc_favor_state_567.source=excluded.source`, role, leader, v.Point, v.Day, v.Count, v.Colors[:], r.Source); e != nil {
		return out, e
	}
	reply = binary.LittleEndian.AppendUint16(nil, out.Delta)
	reply = binary.LittleEndian.AppendUint32(reply, out.Total)
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,?,?)", role, key, h[:], reply, now.UTC().Format(time.RFC3339Nano)); e != nil {
		return out, e
	}
	return out, tx.Commit()
}
