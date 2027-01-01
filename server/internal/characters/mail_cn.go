package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"dnflocal/internal/catalog"
)

// CN 56.0.21 N97 has one 212-byte item per envelope, plus a gold field.
// The GM and dungeon queues both use the same local mail escrow.
const CNMailLimit = 100
const cnMailLifetime = 30 * 24 * 60 * 60

var ErrCNMailUnavailable = errors.New("mail unavailable to recipient")
var ErrCNMailCapacity = errors.New("insufficient mail delivery capacity")

type CNMail struct {
	ID             uint64
	Sender         string
	Lifetime, Gold uint32
	Attachment     MailAttachment
}

func (m CNMail) Supported() bool {
	a := m.Attachment
	if a == (MailAttachment{}) {
		return m.Gold > 0
	}
	if a.Template == 0 || a.Template == 1 || a.Count == 0 || !a.validGrowth() {
		return false
	}
	if a.IsAvatarAttachment() {
		return a.Count == 1 && !a.hasGrowth()
	}
	if a.Space != 0 || a.Avatar {
		return false
	}
	if a.Equipment {
		// Pet and avatar attachments need extra fields and their own bag.
		kind := strings.ToLower(a.Kind)
		return a.Count == 1 && !IsCreatureKind(kind) && !strings.Contains(kind, "creature") && !strings.Contains(kind, "avatar")
	}
	_, _, ok := StackableSlotRange(a.Kind)
	return ok && a.Kind != "" && a.Count <= catalog.EffectiveStackLimit(a.StackLimit)
}

type cnMailReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// Use the same visible set for C96 and C95, including when the legacy queue
// contains text, multi-equipment or other unsupported messages. Leave those
// messages untouched. Permanent mode renews the displayed lifetime on read.
func pendingCNMail(ctx context.Context, q cnMailReader, role int64, permanent bool) ([]CNMail, error) {
	if role <= 0 {
		return nil, ErrCNMailUnavailable
	}
	rows, err := q.QueryContext(ctx, `SELECT m.id,m.sender_name,m.created,a.payload, CASE WHEN r.disposition='native_raw' THEN r.raw_state ELSE NULL END
		FROM mail_text_v106 m JOIN mail_assets_v109 a ON a.mail_id=m.id
		JOIN characters c ON c.id=m.recipient_id
 LEFT JOIN migration_mail_raw r ON r.mail_id=m.id AND r.character_id=m.recipient_id
		WHERE m.recipient_id=? AND c.account='local-stage1' AND m.state IN (1,2) AND a.claimed=0
		ORDER BY m.id`, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now().Unix()
	var out []CNMail
	for len(out) < CNMailLimit && rows.Next() {
		var m CNMail
		var created int64
		var raw string
		var migrated []byte
		if err = rows.Scan(&m.ID, &m.Sender, &created, &raw, &migrated); err != nil {
			return nil, err
		}
		m.Lifetime = cnMailLifetime
		if !permanent {
			if created <= now-cnMailLifetime {
				continue
			}
			if created < now {
				m.Lifetime -= uint32(now - created)
			}
		}
		var assets MailAssets
		if json.Unmarshal([]byte(raw), &assets) != nil || len(assets.Items) > 1 {
			continue
		}
		if err = attachMigratedMailState(&assets, migrated); err != nil {
			return nil, err
		}
		m.Gold = assets.Gold
		if len(assets.Items) == 1 {
			m.Attachment = assets.Items[0]
			if m.Attachment.Template == 0 {
				continue
			}
		}
		if m.Supported() {
			out = append(out, m)
		}
	}
	return out, rows.Err()
}

func (s *Store) PendingCNMail(ctx context.Context, role int64, permanent bool) ([]CNMail, error) {
	return pendingCNMail(ctx, s.db, role, permanent)
}

// Claims are all-or-nothing. Recheck eligibility in the same transaction as
// the conditional escrow update, item placement and wallet credit. A repeated
// ID (including a replay mixed with new IDs) fails the entire batch.
func (s *Store) ClaimCNMail(ctx context.Context, role int64, ids []uint64, permanent bool) error {
	if len(ids) == 0 || len(ids) > CNMailLimit {
		return ErrCNMailUnavailable
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	mails, err := pendingCNMail(ctx, tx, role, permanent)
	if err != nil {
		return err
	}
	pending := make(map[uint64]CNMail, len(mails))
	for _, m := range mails {
		pending[m.ID] = m
	}
	var gold uint64
	for _, id := range ids {
		m, ok := pending[id]
		if !ok {
			return ErrCNMailUnavailable
		}
		delete(pending, id)
		gold += uint64(m.Gold)
		r, err := tx.ExecContext(ctx, "UPDATE mail_assets_v109 SET claimed=1 WHERE mail_id=? AND claimed=0", id)
		if err != nil {
			return err
		}
		if n, err := r.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return ErrCNMailUnavailable
		}
		// N98 removes the envelope. Retain the receipt and release its slot.
		if _, err = tx.ExecContext(ctx, "UPDATE mail_text_v106 SET state=0 WHERE id=? AND recipient_id=?", id, role); err != nil {
			return err
		}
	}
	used, err := usedBagSlots(ctx, tx, role)
	if err != nil {
		return err
	}
	for _, m := range mails {
		if _, unselected := pending[m.ID]; unselected || m.Attachment.Template == 0 {
			continue
		}
		a := m.Attachment
		if a.Equipment {
			origin := fmt.Sprintf("mail:%d:%d:0", m.ID, a.Template)
			err = s.placeMailedEquipment(ctx, tx, role, a, origin, used)
		} else {
			lo, hi, _ := StackableSlotRange(a.Kind)
			_, err = placeStackable(ctx, tx, role, a.Template, a.Count, a.StackLimit, lo, hi, used)
		}
		if err != nil {
			return fmt.Errorf("%w: %w", ErrCNMailCapacity, err)
		}
	}
	if gold > 0 {
		if gold > 4294967295 {
			return ErrCNMailCapacity
		}
		r, err := tx.ExecContext(ctx, `INSERT INTO wallets(character_id,gold) VALUES(?,?)
			ON CONFLICT(character_id) DO UPDATE SET gold=gold+excluded.gold
			WHERE gold+excluded.gold<=4294967295`, role, gold)
		if err != nil {
			return err
		}
		if n, err := r.RowsAffected(); err != nil {
			return err
		} else if n != 1 {
			return ErrCNMailCapacity
		}
	}
	return tx.Commit()
}
