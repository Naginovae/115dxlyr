package main

import (
	"bytes"
	"context"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
	"time"
)

// Keep only the acknowledgement. Replaying a whole inventory snapshot could
// overwrite subsequent changes in the client. A fresh press has a new sequence.
type vaultReceiptCN struct {
	role     int64
	cmd, seq uint16
	body     []byte
	ack      entryPacket
	at       time.Time
}

type vaultSessionCN struct {
	recent [8]vaultReceiptCN
	next   int
}

func (v *vaultSessionCN) apply(store *characters.Store, role int64, cmd, seq uint16, p []byte, inTown bool) ([]entryPacket, error) {
	// Older senders can omit the sequence. Do not coalesce genuine uses of
	// the same slot or amount of gold merely because their bodies match.
	if seq != 0 {
		for _, old := range v.recent {
			if old.role == role && old.cmd == cmd && old.seq == seq && time.Since(old.at) < 30*time.Second {
				if !bytes.Equal(old.body, p) {
					return nil, fmt.Errorf("金库操作序列重复，请重新操作")
				}
				return []entryPacket{old.ack}, nil
			}
		}
	}
	packets, err := vaultCommandCN(store, role, cmd, p, inTown)
	if seq != 0 && err == nil && len(packets) > 0 {
		v.recent[v.next] = vaultReceiptCN{role: role, cmd: cmd, seq: seq, body: bytes.Clone(p), ack: packets[0], at: time.Now()}
		v.next = (v.next + 1) % len(v.recent)
	}
	return packets, err
}

func withVaultsCN(store *characters.Store, role int64, plan []entryPacket, migrated ...bool) ([]entryPacket, error) {
	out := make([]entryPacket, 0, len(plan)+2)
	for _, p := range plan {
		if p.Name != "personal_vault_initialized" {
			out = append(out, p)
			continue
		}
		p.Body = append(p.Body, 0)
		out = append(out, p)
		for _, space := range []byte{characters.SecondVaultSpace, characters.AccountVaultSpace} {
			if space == characters.AccountVaultSpace && len(migrated) > 0 && migrated[0] {
				continue
			}
			v, e := store.VaultPage(context.Background(), role, space)
			if e != nil {
				return nil, e
			}
			name := "second_vault_initialized"
			if space == characters.AccountVaultSpace {
				name = "account_vault_initialized"
			}
			out = append(out, entryPacket{name, 0, 13, gamewire.VaultListCN(v)})
		}
	}
	return out, nil
}

func vaultUpgradeRepliesCN(store *characters.Store, role int64, space byte, purchase bool) ([]entryPacket, error) {
	v, e := store.VaultPage(context.Background(), role, space)
	if e != nil {
		return nil, e
	}
	var out []entryPacket
	if space != characters.AccountVaultSpace {
		out = append(out, entryPacket{"personal_vault_capacity", 0, 66, gamewire.VaultNoticeCN(space, v.Capacity)})
	} else if purchase {
		ack := make([]byte, 16)
		ack[0] = 1
		out = append(out, entryPacket{"account_vault_purchased", 1, 306, ack})
	}
	out = append(out, entryPacket{"vault_contents", 0, 13, gamewire.VaultListCN(v)})
	return out, nil
}

func isVaultCommandCN(store *characters.Store, cmd uint16, p []byte) bool {
	switch cmd {
	case 305, 306, 307, 308, 400:
		return true
	case 20:
		return len(p) > 0 && characters.IsVaultSpace(p[0])
	case 44:
		return len(p) == 16 && p[2] == 0 && store.IsVaultTicket(binary.LittleEndian.Uint32(p[7:]))
	case 507:
		return len(p) == 80 && binary.LittleEndian.Uint32(p[7:]) == 147
	}
	return false
}

func vaultRefusalCN(cmd uint16, p []byte) []byte {
	if cmd == 20 && len(p) > 0 {
		return gamewire.VaultSortReplyCN(p[0], false)
	}
	if cmd == 507 {
		return shopMedicineRefusal507(p)
	}
	return characters.Refusal()
}

func vaultCommandCN(store *characters.Store, role int64, cmd uint16, p []byte, inTown bool) ([]entryPacket, error) {
	if !inTown {
		return nil, fmt.Errorf("请在城镇或赛丽亚房间使用金库")
	}
	ctx := context.Background()
	invalid := fmt.Errorf("无效的金库请求，未扣费")
	switch cmd {
	case 305, 306, 307, 308:
		var amount uint32
		if cmd < 307 {
			if len(p) != 0 {
				return nil, invalid
			}
		} else {
			if len(p) != 8 && len(p) != 16 {
				return nil, invalid
			}
			amount = binary.LittleEndian.Uint32(p)
		}
		if e := store.AccountVaultCommand(ctx, role, cmd, amount); e != nil {
			return nil, e
		}
		ack := make([]byte, 8)
		if cmd == 306 {
			ack = make([]byte, 16)
		}
		ack[0] = 1
		binary.LittleEndian.PutUint32(ack[1:], amount)
		v, e := store.VaultPage(ctx, role, characters.AccountVaultSpace)
		if e != nil {
			return nil, e
		}
		items, e := store.Items(ctx, role)
		if e != nil {
			return nil, e
		}
		gold, e := store.Gold(ctx, role)
		if e != nil {
			return nil, e
		}
		return []entryPacket{{"account_vault_success", 1, cmd, ack}, {"vault_bag_updated", 0, 13, gamewire.MainInventorySnapshot(items, gold)}, {"account_vault_updated", 0, 13, gamewire.VaultListCN(v)}}, nil
	case 20:
		order, e := gamewire.VaultSortCN(p)
		if e != nil {
			return nil, e
		}
		if e = store.SortVault(ctx, role, p[0], order); e != nil {
			return nil, e
		}
		v, e := store.VaultPage(ctx, role, p[0])
		if e != nil {
			return nil, e
		}
		return []entryPacket{{"vault_sort", 1, 20, gamewire.VaultSortReplyCN(p[0], true)}, {"vault_sorted", 0, 13, gamewire.VaultListCN(v)}}, nil
	}
	var expected uint32
	ack := make([]byte, 16)
	ack[0] = 1
	switch cmd {
	case 400:
		if len(p) != 8 && len(p) != 16 {
			return nil, invalid
		}
		for _, b := range p[2:] {
			if b != 0 {
				return nil, invalid
			}
		}
	case 44:
		if len(p) != 16 || p[2] != 0 || binary.LittleEndian.Uint32(p[11:]) != 0 || p[15] != 0 {
			return nil, invalid
		}
		expected = binary.LittleEndian.Uint32(p[7:])
		if expected == 0 {
			return nil, invalid
		}
		ack = append([]byte{1}, p[:11]...)
	case 507:
		if len(p) != 80 || binary.LittleEndian.Uint32(p[7:]) != 147 {
			return nil, invalid
		}
		for j, b := range p {
			if j < 2 || j >= 7 && j < 11 {
				continue
			}
			if j == 63 && b != 1 || j != 63 && b != 0 {
				return nil, invalid
			}
		}
		copy(ack[1:4], p[:3])
		copy(ack[4:8], p[7:11])
		ack[8] = 1
	default:
		return nil, invalid
	}
	item, space, _, e := store.UseVaultTicket(ctx, role, binary.LittleEndian.Uint16(p), expected, cmd == 507)
	if e != nil {
		return nil, e
	}
	pages, e := vaultUpgradeRepliesCN(store, role, space, false)
	if e != nil {
		return nil, e
	}
	row := gamewire.EmptyItemRecord(item.Slot)
	if item.Quantity != 0 {
		row = gamewire.StoredItemRecord(item)
	}
	out := []entryPacket{{"vault_ticket_ack", 1, cmd, ack}, {"vault_ticket_updated", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{row}, false)}}
	return append(out, pages...), nil
}
