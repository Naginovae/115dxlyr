package main

import (
	"context"
	"errors"
	"fmt"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func mailboxCNAlarm(ctx context.Context, store *characters.Store, role characters.Role) (entryPacket, error) {
	mails, err := store.PendingCNMail(ctx, role.ID, permanentItems)
	if err != nil || len(mails) == 0 {
		return entryPacket{}, err
	}
	return cnMailAlarm(len(mails)), nil
}

func cnMailAlarm(count int) entryPacket {
	return entryPacket{"mail_cn_pending", 0, 99, gamewire.CNMailAlarm(count)}
}

func cnMailList(ctx context.Context, store *characters.Store, role int64) (entryPacket, error) {
	mails, err := store.PendingCNMail(ctx, role, permanentItems)
	if err != nil {
		return entryPacket{}, err
	}
	body, err := gamewire.CNMailList(mails)
	return entryPacket{"mail_cn_list", 0, 97, body}, err
}

// CN 56.0.21 C96 sends the list before the open acknowledgement. Account
// mail is a separate empty N2337 page. Only C95 operates on character mail.
func mailboxCNPackets(ctx context.Context, store *characters.Store, role characters.Role, id uint16, plain []byte) ([]entryPacket, error) {
	if role.ID <= 0 {
		return nil, characters.ErrCNMailUnavailable
	}
	switch id {
	case 96:
		kind, err := gamewire.DecodeCNMailOpen(plain)
		if err != nil {
			return nil, err
		}
		list := entryPacket{"mail_cn_account_page", 0, 2337, make([]byte, 5)}
		if kind == 0 {
			if list, err = cnMailList(ctx, store, role.ID); err != nil {
				return nil, err
			}
		}
		return []entryPacket{list, {"mail_cn_opened", 1, id, gamewire.CNMailOpen(kind)}}, nil
	case 95:
		ids, err := gamewire.DecodeCNMailClaim(plain)
		if err != nil {
			return []entryPacket{{"mail_cn_invalid_claim", 1, id, gamewire.CNMailFailure(19)}}, nil
		}
		before, e := store.PendingCNMail(ctx, role.ID, permanentItems)
		if e != nil {
			return nil, e
		}
		avatarClaim := false
		for _, m := range before {
			if m.Attachment.IsAvatarAttachment() {
				for _, id := range ids {
					if m.ID == id {
						avatarClaim = true
					}
				}
			}
		}
		if err = store.ClaimCNMail(ctx, role.ID, ids, permanentItems); err != nil {
			var code uint16
			switch {
			case errors.Is(err, characters.ErrCNMailCapacity):
				code = 4
			case errors.Is(err, characters.ErrCNMailUnavailable):
				code = 21
			default:
				return nil, err
			}
			list, err := cnMailList(ctx, store, role.ID)
			if err != nil {
				return nil, err
			}
			return []entryPacket{{"mail_cn_claim_rejected", 1, id, gamewire.CNMailFailure(code)}, list}, nil
		}
		inventory, err := mailInventory(ctx, store, role.ID)
		if err != nil {
			return nil, err
		}
		remaining, err := store.PendingCNMail(ctx, role.ID, permanentItems)
		if err != nil {
			return nil, err
		}
		packets := []entryPacket{inventory}
		if avatarClaim {
			items, e := store.Items(ctx, role.ID)
			if e != nil {
				return nil, e
			}
			packets = append(packets, migratedAvatarPackets(items)...)
		}
		if store.OddInventoryEnabled() {
			items, e := store.Items(ctx, role.ID)
			if e != nil {
				return nil, e
			}
			p, e := oddInventoryPacket567(items)
			if e != nil {
				return nil, e
			}
			packets = append(packets, p)
		}
		return append(packets, entryPacket{"mail_cn_claimed", 1, id, gamewire.CNMailClaim(ids)}, entryPacket{"mail_cn_removed", 0, 98, gamewire.CNMailRemove(ids)}, cnMailAlarm(len(remaining))), nil
	default:
		return nil, fmt.Errorf("unsupported CN mail operation %d", id)
	}
}
