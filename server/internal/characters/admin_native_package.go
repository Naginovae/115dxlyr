package characters

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

type AdminNativeRole struct {
	Role                          int64
	Name                          string
	Profession, Growth, SlotFlags byte
}
type AdminNativeRolePlan struct {
	Role                  int64
	Name                  string
	Profession, Growth    byte
	SlotBefore, SlotAfter byte
	Items                 []catalog.GMPackageGift
}
type AdminNativePlan struct {
	Kind  string
	Roles []AdminNativeRolePlan
}

func nativeRoleList(ctx context.Context, tx *sql.Tx) ([]AdminNativeRole, error) {
	rows, e := tx.QueryContext(ctx, rosterSelect+" ORDER BY c.id")
	if e != nil {
		return nil, e
	}
	var out []AdminNativeRole
	for rows.Next() {
		r, e := scanRosterRole(rows)
		if e != nil {
			rows.Close()
			return nil, e
		}
		out = append(out, AdminNativeRole{Role: r.ID, Name: r.Name, Profession: r.Profession, Growth: r.Growth})
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='character_equipment_slots')").Scan(&exists); e != nil {
		return nil, e
	}
	if exists {
		for i := range out {
			if e = tx.QueryRowContext(ctx, "SELECT coalesce((SELECT flags FROM character_equipment_slots WHERE character_id=?),0)", out[i].Role).Scan(&out[i].SlotFlags); e != nil {
				return nil, e
			}
		}
	}
	return out, nil
}

// Unlike roster List, this preview does not refresh fatigue or create tables.
func (s *Store) AdminNativeRoles(ctx context.Context) ([]AdminNativeRole, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	v, e := nativeRoleList(ctx, tx)
	if e != nil {
		return nil, e
	}
	return v, tx.Commit()
}
func nativeGiftState(g catalog.GMPackageGift) (MailAttachment, []byte, error) {
	a := MailAttachment{Equipment: true, Template: g.Template, Count: 1, Kind: g.Kind, Durability: g.Durability}
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint32(raw[2:], g.Template)
	binary.LittleEndian.PutUint16(raw[11:], g.Durability)
	switch g.Kind {
	case "[title name]":
		if g.Template < 400330836 || g.Template > 400330885 || g.Skill == 0 || g.Pool == 0 || g.Index == 0 || g.OddType != 0 || g.OddMax != 0 {
			return a, nil, fmt.Errorf("invalid native title package")
		}
		binary.LittleEndian.PutUint32(raw[6:], 999999998)
		binary.LittleEndian.PutUint16(raw[97:], g.Pool)
		raw[99] = g.Index
	case "[odd]":
		if g.Template != 400410181 || g.Skill != 0 || g.Pool != 0 || g.Index != 0 || !(g.OddType == 6 && g.OddMax == 30 || g.OddType == 15 && g.OddMax == 5 || g.OddType == 16 && g.OddMax == 50) {
			return a, nil, fmt.Errorf("invalid native jade package")
		}
		binary.LittleEndian.PutUint32(raw[6:], 999999999)
		for i := 128; i < 132; i++ {
			raw[i] = g.OddType
			raw[i+4] = g.OddMax
		}
	default:
		return a, nil, fmt.Errorf("invalid GM native gift")
	}
	return a, raw, nil
}

// AdminSendNativePackage commits a server-produced source plan once. It has
// no HTTP raw-state input. All target identities and capacity are revalidated
// within the write transaction; no partial delivery on a full mailbox.
func (s *Store) AdminSendNativePackage(ctx context.Context, key string, plan AdminNativePlan) (string, error) {
	if len(plan.Roles) == 0 || len(plan.Roles) > 200 || !(plan.Kind == "titles" || plan.Kind == "jades" || plan.Kind == "both" || plan.Kind == "slots") {
		return "", fmt.Errorf("invalid GM package plan")
	}
	payload, e := json.Marshal(plan)
	if e != nil {
		return "", e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	if r, ok, e := adminReplay(ctx, tx, key, "native-package", string(payload)); e != nil || ok {
		return r, e
	}
	actual, e := nativeRoleList(ctx, tx)
	if e != nil {
		return "", e
	}
	byRole := map[int64]AdminNativeRole{}
	for _, r := range actual {
		byRole[r.Role] = r
	}
	seen := map[int64]bool{}
	type prepared struct {
		role       int64
		attachment MailAttachment
		raw        []byte
	}
	var items []prepared
	for _, r := range plan.Roles {
		now, ok := byRole[r.Role]
		if !ok || seen[r.Role] || r.Name != now.Name || r.Profession != now.Profession || r.Growth != now.Growth {
			return "", fmt.Errorf("GM package role changed")
		}
		seen[r.Role] = true
		if plan.Kind == "slots" {
			if len(r.Items) != 0 || r.SlotBefore != now.SlotFlags || r.SlotAfter != r.SlotBefore|SlotSupport|SlotMagicStone|SlotEarring {
				return "", fmt.Errorf("slot plan changed; preview again")
			}
			continue
		}
		if len(r.Items) == 0 || len(r.Items) > 4 {
			return "", fmt.Errorf("invalid role package item count")
		}
		m, e := pendingCNMail(ctx, tx, r.Role, true)
		if e != nil {
			return "", e
		}
		if len(m)+len(r.Items) > CNMailLimit {
			return "", fmt.Errorf("role %d mail capacity exhausted", r.Role)
		}
		for _, g := range r.Items {
			a, raw, e := nativeGiftState(g)
			if e != nil {
				return "", e
			}
			items = append(items, prepared{r.Role, a, raw})
		}
	}
	if plan.Kind == "slots" {
		for _, r := range plan.Roles {
			for expansion := 0; expansion < 3; expansion++ {
				if e = UnlockEquipmentSlotTx(ctx, tx, r.Role, expansion); e != nil {
					return "", e
				}
			}
		}
	} else {
		now := time.Now().Unix()
		for i, v := range items {
			r, e := tx.ExecContext(ctx, "INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key) VALUES(?,?,?, ?,?,1,?)", v.role, v.role, "GM", "职业原生装备套餐", now, fmt.Sprintf("admin-native:%s:%d", key, i))
			if e != nil {
				return "", e
			}
			id, e := r.LastInsertId()
			if e != nil {
				return "", e
			}
			p, e := json.Marshal(MailAssets{Items: []MailAttachment{v.attachment}})
			if e != nil {
				return "", e
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)", id, string(p)); e != nil {
				return "", e
			}
			// Reuse the existing internal 212-byte mail escrow, not external JSON.
			// The normal N97/C95 projection preserves title and odd attributes.
			if _, e = tx.ExecContext(ctx, "INSERT INTO migration_mail_raw(mail_id,character_id,item_id,quantity,raw_state,expires_at,disposition) VALUES(?,?,?,?,?,?,'native_raw')", id, v.role, v.attachment.Template, 1, v.raw, now+cnMailLifetime); e != nil {
				return "", e
			}
		}
	}
	result, e := json.Marshal(map[string]any{"kind": plan.Kind, "roles": len(plan.Roles), "items": len(items)})
	if e != nil {
		return "", e
	}
	if e = adminRecord(ctx, tx, key, "native-package", string(payload), string(result)); e != nil {
		return "", e
	}
	return string(result), tx.Commit()
}

// AdminNativeReceipt is a read-only exact preview digest replay. A slot unlock
// changes its own subsequent preview, so clients retry the original receipt.
func (s *Store) AdminNativeReceipt(ctx context.Context, key, digest string) (string, bool, error) {
	var exists bool
	if e := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='admin_operations_v114')").Scan(&exists); e != nil || !exists {
		return "", false, e
	}
	var kind, payload, result string
	e := s.db.QueryRowContext(ctx, "SELECT kind,payload,result FROM admin_operations_v114 WHERE request_key=?", key).Scan(&kind, &payload, &result)
	if e == sql.ErrNoRows {
		return "", false, nil
	}
	if e != nil {
		return "", false, e
	}
	h := sha256.Sum256([]byte(payload))
	if kind != "native-package" || hex.EncodeToString(h[:]) != digest {
		return "", false, fmt.Errorf("native package receipt conflict")
	}
	return result, true, nil
}
