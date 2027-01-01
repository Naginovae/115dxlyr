package main

import (
	"context"
	"crypto/sha256"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
	"time"
)

func marriageCommand(op uint16) bool {
	return op == 1026 || op == 1027 || op == 1029 || op == 1030 || op == 1031 || op >= 1039 && op <= 1045
}
func marriageDay(now time.Time) string { return now.Local().Format("20060102") }
func marriagePartner(ctx context.Context, s *characters.Store, role int64, r characters.MarriageRelation) ([]byte, error) {
	if r.State != 4 {
		return []byte{0}, nil
	}
	partner := r.Partner(role)
	roles, e := s.List(ctx)
	if e != nil {
		return nil, e
	}
	for _, x := range roles {
		if x.ID == partner {
			items, e := s.Items(ctx, partner)
			if e != nil {
				return nil, e
			}
			return gamewire.MarriagePartnerCard(gamewire.MarriageContext(r), x, items)
		}
	}
	return nil, fmt.Errorf("marriage partner missing")
}
func marriagePublish(ctx context.Context, s *characters.Store, role int64, home bool, now time.Time, lookup func(uint32) (catalog.Item, bool), send func(byte, uint16, []byte) error) error {
	r, e := s.Marriage(ctx, role)
	if e != nil {
		return e
	}
	if e = send(0, 991, gamewire.MarriageInfo(r)); e != nil {
		return e
	}
	if r.State != 4 {
		return nil
	}
	card, e := marriagePartner(ctx, s, role, r)
	if e != nil {
		return e
	}
	if e = send(1, 1029, card); e != nil {
		return e
	}
	h, e := s.MarriageHome(ctx, role, marriageDay(now))
	if e != nil {
		return e
	}
	if e = send(0, 999, gamewire.MarriageRoomBody(h)); e != nil {
		return e
	}
	if e = send(0, 1003, gamewire.MarriageTreeBody(h.Tree)); e != nil {
		return e
	}
	if home {
		if e = send(0, 1000, gamewire.MarriageStorageBody(h)); e != nil {
			return e
		}
	}
	var score uint64
	for _, i := range h.Room {
		d, ok := lookup(i.Item)
		if ok {
			nums := catalog.SectionTokens(d.Source, "[need material]")
			for j := 1; j < len(nums); j += 2 {
				if nums[j].Type == 0 && nums[j].Value > 0 {
					score += uint64(nums[j].Value)
				}
			}
		}
	}
	b := make([]byte, 14)
	binary.LittleEndian.PutUint32(b, uint32(role))
	binary.LittleEndian.PutUint32(b[4:], uint32(r.Partner(role)))
	b[8], b[9] = r.State, r.Ring
	binary.LittleEndian.PutUint32(b[10:], uint32(min(score, uint64(^uint32(0)))))
	return send(0, 1004, b)
}
func marriageTreeReward(key string) characters.MarriageStored {
	h := sha256.Sum256([]byte(key))
	n := int(binary.LittleEndian.Uint32(h[:]) % 100000)
	switch {
	case n < 40000:
		return characters.MarriageStored{Item: 10002609, Count: 2}
	case n < 80000:
		return characters.MarriageStored{Item: 10002901, Count: 2}
	case n < 90000:
		return characters.MarriageStored{Item: 10002758, Count: 1}
	case n < 95000:
		return characters.MarriageStored{Item: 10002609, Count: 3}
	case n < 99000:
		return characters.MarriageStored{Item: 10002901, Count: 5}
	default:
		return characters.MarriageStored{Item: 10002609, Count: 5}
	}
}
func handleMarriage(ctx context.Context, s *characters.Store, rules *catalog.MarriageRules, role int64, op uint16, b []byte, key string, town, home bool, lookup func(uint32) (catalog.Item, bool), send func(byte, uint16, []byte) error) (bool, error) {
	r, e := s.Marriage(ctx, role)
	if e != nil {
		return false, e
	}
	if !town {
		return false, send(1, op, gamewire.MarriageResult(-4))
	}
	var result int32
	var ack []byte
	var notify []entryPacket
	var bags bool
	now := time.Now()
	day := marriageDay(now)
	switch op {
	case 1026:
		var t uint32
		var operation, a, c byte
		if len(b) < 7 || len(b) > 16 {
			result = -3
		} else {
			t = binary.LittleEndian.Uint32(b)
			operation, a, c = b[4], b[5], b[6]
			if e = s.ChangeMarriage(ctx, role, int64(t), operation, rules, now, key, b); e != nil {
				result = -3
			}
		}
		ack = gamewire.MarriageProposalAck(result, t, operation, a, c)
		if e = send(1, op, ack); e != nil {
			return false, e
		}
		if result == 0 {
			if operation == 1 || operation == 2 {
				if e = send(0, 989, gamewire.MarriageResponse(0, t, operation, a, c, 0)); e != nil {
					return false, e
				}
			} else {
				if e = send(0, 993, []byte{operation}); e != nil {
					return false, e
				}
				if e = send(0, 999, gamewire.MarriageRoomBody(characters.MarriageHome{})); e != nil {
					return false, e
				}
			}
			return false, marriagePublish(ctx, s, role, home, now, lookup, send)
		}
		return false, nil
	case 1027:
		if len(b) < 9 || len(b) > 16 {
			return false, send(1, op, gamewire.MarriageResult(-3))
		}
		t := binary.LittleEndian.Uint32(b)
		operation, a, c, response := b[4], b[5], b[6], b[7]
		if int64(t) != r.Partner(role) || r.ID == 0 || operation == 1 && r.State != 1 && r.State != 4 || operation == 2 && r.State != 4 || operation != 1 && operation != 2 {
			result = -2
		}
		return false, send(1, op, append([]byte{1}, gamewire.MarriageResponse(result, t, operation, a, c, response)...))
	case 1029:
		ack, e = marriagePartner(ctx, s, role, r)
		if e != nil {
			ack = []byte{0}
		}
		return false, send(1, op, ack)
	case 1030:
		if len(b) < 6 || len(b) > 16 {
			result = -2
		} else if e = s.MarriageRing(ctx, role, binary.LittleEndian.Uint16(b[1:]), b[5], rules, key, b); e != nil {
			result = -7
		}
		updated, _ := s.Marriage(ctx, role)
		ack = gamewire.MarriageResult(result, updated.Ring)
		if result == 0 {
			bags = true
			notify = append(notify, entryPacket{"marriage_ring", 0, 992, []byte{updated.Ring}})
		}
	case 1031:
		if len(b) < 3 || len(b) > 16 {
			result = -1
		} else if e = s.MarriageLove(ctx, role, binary.LittleEndian.Uint16(b[1:]), rules, key, b); e != nil {
			result = -2
		}
		ack = gamewire.MarriageResult(result)
		if result == 0 {
			bags = true
			updated, _ := s.Marriage(ctx, role)
			v := make([]byte, 8)
			binary.LittleEndian.PutUint32(v, uint32(role))
			binary.LittleEndian.PutUint32(v[4:], updated.Love)
			notify = append(notify, entryPacket{"marriage_love", 0, 994, v})
		}
	case 1039:
		close := byte(1)
		if len(b) >= 2 {
			close = b[1]
		}
		if !home || r.State != 4 || close > 1 {
			result = -2
		}
		ack = gamewire.MarriageResult(result, close)
		if e = send(1, op, ack); e != nil {
			return false, e
		}
		if result == 0 && close == 0 {
			h, e := s.MarriageHome(ctx, role, day)
			if e != nil {
				return false, e
			}
			return false, send(0, 1000, gamewire.MarriageStorageBody(h))
		}
		return false, nil
	case 1040:
		if !home || len(b) < 15 {
			result = -2
		} else if e = s.MoveMarriageFurniture(ctx, role, b[1], binary.LittleEndian.Uint16(b[2:]), binary.LittleEndian.Uint32(b[4:]), b[8], binary.LittleEndian.Uint16(b[9:]), binary.LittleEndian.Uint32(b[11:]), key, b); e != nil {
			result = -1
		}
		ack = gamewire.MarriageResult(result)
	case 1041:
		if !home || len(b) < 11 {
			result = -2
		} else if e = s.DeleteMarriageFurniture(ctx, role, binary.LittleEndian.Uint16(b[1:]), binary.LittleEndian.Uint32(b[3:]), binary.LittleEndian.Uint32(b[7:]), key, b); e != nil {
			result = -1
		}
		ack = []byte{0}
		if result == 0 {
			ack[0] = 1
		}
	case 1042, 1043, 1044, 1045:
		var slot uint16
		var item uint32
		var reward characters.MarriageStored
		if op == 1042 || op == 1043 {
			if len(b) >= 7 {
				slot = binary.LittleEndian.Uint16(b[1:])
				item = binary.LittleEndian.Uint32(b[3:])
			}
		}
		if op == 1044 {
			reward = marriageTreeReward(key)
		}
		if !home {
			result = -2
		} else if e = s.MarriageTreeAction(ctx, role, op, slot, item, now, day, key, b, lookup, reward); e != nil {
			result = -1
		}
		ack = gamewire.MarriageResult(result)
		if result == 0 {
			bags = op != 1045
			if op == 1044 {
				v := binary.LittleEndian.AppendUint16(nil, 1)
				v = binary.LittleEndian.AppendUint32(v, reward.Item)
				v = binary.LittleEndian.AppendUint32(v, reward.Count)
				notify = append(notify, entryPacket{"marriage_tree_reward", 0, 1005, v})
			}
		}
	default:
		return false, fmt.Errorf("unknown marriage operation")
	}
	if e = send(1, op, ack); e != nil {
		return false, e
	}
	if result == 0 {
		for _, n := range notify {
			if e = send(n.Kind, n.ID, n.Body); e != nil {
				return false, e
			}
		}
		return bags, marriagePublish(ctx, s, role, home, now, lookup, send)
	}
	return false, nil
}
