package characters

import (
	"context"
	"encoding/json"
	"fmt"
)

// AdminMailReceipt includes claimed attachments for the GM's delivery history.
// Keep game mailbox visibility and claim logic separate from the audit view.
type AdminMailReceipt struct {
	Mail
	Claimed bool
}

func (s *Store) AdminMailHistory(ctx context.Context, role int64) ([]AdminMailReceipt, error) {
	if role <= 0 {
		return nil, fmt.Errorf("请选择角色")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT m.id,m.sender_name,m.body,m.created,coalesce(a.payload,''),coalesce(a.claimed,0),CASE WHEN r.disposition='native_raw' THEN r.raw_state ELSE NULL END
    FROM mail_text_v106 m JOIN characters c ON c.id=m.recipient_id
    LEFT JOIN mail_assets_v109 a ON m.id=a.mail_id
    LEFT JOIN migration_mail_raw r ON r.mail_id=m.id AND r.character_id=m.recipient_id
    WHERE c.account NOT LIKE 'deleted:%' AND c.id=? AND (m.state<>0 OR a.claimed=1)
    ORDER BY m.id DESC LIMIT 200`, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AdminMailReceipt
	for rows.Next() {
		var m AdminMailReceipt
		var payload string
		var migrated []byte
		if err := rows.Scan(&m.ID, &m.Sender, &m.Body, &m.Created, &payload, &m.Claimed, &migrated); err != nil {
			return nil, err
		}
		if payload != "" {
			if err := json.Unmarshal([]byte(payload), &m.Assets); err != nil {
				return nil, fmt.Errorf("无法读取邮件 %d 的附件", m.ID)
			}
		}
		if err = attachMigratedMailState(&m.Assets, migrated); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
