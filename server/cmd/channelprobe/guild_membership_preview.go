package main

import (
	"bytes"
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"errors"
	"fmt"
	"math"
	"time"
)

type guildPreviewPacket struct {
	kind byte
	op   uint16
	body []byte
}
type guildPreviewReplay struct {
	body    []byte
	packets []guildPreviewPacket
}
type guildMembershipPreview struct {
	role           int64
	name, message  string
	permit, synced bool
	replay         map[string]guildPreviewReplay
}

func (s *guildMembershipPreview) forRole(role int64) {
	if s.role != role {
		*s = guildMembershipPreview{role: role, replay: make(map[string]guildPreviewReplay)}
	}
}
func guildSendPreview(p []guildPreviewPacket, send func(byte, uint16, []byte) error) error {
	for _, v := range p {
		if e := send(v.kind, v.op, v.body); e != nil {
			return e
		}
	}
	return nil
}
func guildAck(op uint16, b []byte) []guildPreviewPacket { return []guildPreviewPacket{{1, op, b}} }
func guildError(op, code uint16) []guildPreviewPacket {
	return guildAck(op, gamewire.GuildActionErrorCN(code))
}
func guildProfilePackets(p *characters.GuildProfile, h characters.GuildHallDisplay, role characters.Role, server byte, rules catalog.GuildRules, now time.Time) ([]guildPreviewPacket, []guildPreviewPacket, error) {
	if p == nil {
		return nil, nil, nil
	}
	if role.ID <= 0 || role.ID > math.MaxUint16 || p.Guild.ID <= 0 || p.Guild.ID > math.MaxUint32 {
		return nil, nil, fmt.Errorf("guild identity outside wire")
	}
	tag, e := gamewire.GuildTag283CN(uint16(role.ID), uint32(p.Guild.ID), p.Guild.Name)
	if e != nil {
		return nil, nil, e
	}
	grade, e := gamewire.GuildMemberGradeCN(p.Member.Rank)
	if e != nil {
		return nil, nil, e
	}
	info, e := gamewire.GuildInfo70CN(p, h, rules, server, now)
	if e != nil {
		return nil, nil, e
	}
	npc, e := gamewire.GuildNPC1811CN(h)
	if e != nil {
		return nil, nil, e
	}
	benefits, e := gamewire.GuildBenefits1813CN(h, role.ID)
	if e != nil {
		return nil, nil, e
	}
	head := []guildPreviewPacket{{0, 283, tag}, {0, 127, grade}, {0, 70, info}}
	hall := []guildPreviewPacket{{0, 1811, npc}, {0, 1813, benefits}}
	for _, b := range h.Benefits {
		hall = append(hall, guildPreviewPacket{0, 1812, gamewire.GuildBenefit1812CN(b)})
	}
	hall = append(hall, guildPreviewPacket{0, 1814, append([]byte(nil), h.Trainer[:]...)})
	// N473 is not sent here: persistent combat stats have not yet been wired
	// into the current build's actor_detail, so no fake active combat icon.
	return head, hall, nil
}
func guildReadProfilePackets(ctx context.Context, store *characters.Store, role characters.Role, server byte, rules catalog.GuildRules, now time.Time) (*characters.GuildProfile, []guildPreviewPacket, []guildPreviewPacket, error) {
	p, e := store.GuildProfile(ctx, "local-stage1", role.ID)
	if e != nil || p == nil {
		return p, nil, nil, e
	}
	h, e := store.GuildHallDisplay(ctx, "local-stage1", role.ID, now)
	if e != nil {
		return p, nil, nil, e
	}
	head, hall, e := guildProfilePackets(p, h, role, server, rules, now)
	return p, head, hall, e
}
func (s *guildMembershipPreview) sync(ctx context.Context, store *characters.Store, role characters.Role, server byte, rules catalog.GuildRules, now time.Time, send func(byte, uint16, []byte) error) error {
	s.forRole(role.ID)
	if s.synced {
		return nil
	}
	_, head, hall, e := guildReadProfilePackets(ctx, store, role, server, rules, now)
	if e != nil {
		return e
	}
	if e = guildSendPreview(append(head, hall...), send); e != nil {
		return e
	}
	s.synced = true
	return nil
}
func (s *guildMembershipPreview) handle(ctx context.Context, store *characters.Store, role characters.Role, op uint16, body []byte, key string, server byte, rules catalog.GuildRules, now time.Time, send func(byte, uint16, []byte) error) (bool, error) {
	if !gamewire.GuildMembershipOpcode(op) {
		return false, nil
	}
	s.forRole(role.ID)
	if old, ok := s.replay[key]; ok {
		if !bytes.Equal(old.body, body) {
			return true, characters.ErrGuildConflict
		}
		return true, guildSendPreview(old.packets, send)
	}
	r, e := gamewire.ParseGuildMembershipRequest(op, body)
	if e != nil {
		switch op {
		case 156, 731:
			return true, guildSendPreview(guildAck(op, gamewire.GuildNameCheckCN(false)), send)
		case 350:
			return true, guildSendPreview(guildAck(op, gamewire.GuildApproveReplyCN(38, 0, 0)), send)
		}
		return true, guildSendPreview(guildError(op, 45), send)
	}
	var packets []guildPreviewPacket
	done := func(cache bool) (bool, error) {
		if cache && len(s.replay) < 1024 {
			s.replay[key] = guildPreviewReplay{body: bytes.Clone(body), packets: packets}
		}
		return true, guildSendPreview(packets, send)
	}
	fail := func(code uint16) (bool, error) { packets = guildError(op, code); return done(false) }
	ack := func(b []byte) { packets = append(packets, guildPreviewPacket{1, op, b}) }
	notify := func(op uint16, b []byte) { packets = append(packets, guildPreviewPacket{0, op, b}) }
	account := "local-stage1"
	// State changes are only enabled in a copied-save, single-local-client
	// preview. The source's peer party/invite broadcasts are not emulated.
	switch op {
	case 158:
		s.name, s.message, s.permit = "", "", false
		return done(false)
	case 735:
		s.name, s.message, s.permit = "", "", false
		return done(false)
	case 156:
		ok, e := store.GuildNameAvailable(ctx, account, role.ID, r.Name)
		if e != nil {
			return true, e
		}
		s.permit = false
		if ok {
			s.name = r.Name
		} else {
			s.name = ""
		}
		ack(gamewire.GuildNameCheckCN(ok))
		return done(false)
	case 731:
		s.message = r.Message
		s.permit = false
		ack(gamewire.GuildNameCheckCN(true))
		return done(false)
	case 733:
		p, e := store.GuildProfile(ctx, account, role.ID)
		if e != nil {
			return true, e
		}
		if p != nil {
			return fail(33)
		}
		if s.name == "" {
			s.name = r.Name
		}
		if s.name == "" || r.Name != "" && r.Name != s.name && r.Name != role.Name {
			return fail(1)
		} // explicit peer request unsupported
		ok, e := store.GuildNameAvailable(ctx, account, role.ID, s.name)
		if e != nil {
			return true, e
		}
		if !ok {
			return fail(1)
		}
		s.permit = true
		ack([]byte{1})
		notify(673, []byte{1})
		return done(false)
	case 68:
		if !s.permit || s.name == "" || role.ID <= 0 || role.ID > math.MaxUint16 {
			return fail(45)
		}
		id, e := store.FoundGuild(ctx, account, role.ID, characters.GuildFoundingPlan{RequestID: key, Name: s.name, PromoteMessage: s.message, Fee: int64(rules.FoundingGold), PermitApproved: true}, now)
		if e != nil {
			if errors.Is(e, characters.ErrGuildFunds) {
				return fail(1)
			}
			if errors.Is(e, characters.ErrGuildCooldown) {
				return fail(104)
			}
			if errors.Is(e, characters.ErrGuildConflict) {
				p, readE := store.GuildProfile(ctx, account, role.ID)
				if readE != nil {
					return true, readE
				}
				if p != nil {
					return fail(33)
				}
				return fail(31)
			}
			return true, e
		}
		p, head, hall, e := guildReadProfilePackets(ctx, store, role, server, rules, now)
		if e != nil || p == nil {
			return true, fmt.Errorf("created guild profile unavailable: %v", e)
		}
		created, e := gamewire.GuildCreate71CN(uint32(id), p.Guild.Name)
		if e != nil {
			return true, e
		}
		enter, e := gamewire.GuildEnter58CN(uint32(id), uint32(role.ID), p.Guild.Name, role.Name)
		if e != nil {
			return true, e
		}
		gold, e := store.Gold(ctx, role.ID)
		if e != nil {
			return true, e
		}
		ack([]byte{1})
		notify(71, created)
		packets = append(packets, head...)
		notify(58, enter)
		packets = append(packets, hall...)
		notify(14, gamewire.SpaceItemUpdate(0, []gamewire.SpaceRow{{Record: gamewire.GoldRecord(gold)}}))
		s.name, s.message, s.permit = "", "", false
		s.synced = true
		return done(true)
	case 339:
		_, head, hall, e := guildReadProfilePackets(ctx, store, role, server, rules, now)
		if e != nil {
			return true, e
		}
		packets = append(head, hall...)
		return done(false)
	case 347:
		ack([]byte{1})
		return done(false)
	case 1445:
		rows, e := store.SearchGuilds(ctx, account, role.ID, r.Name)
		if e != nil {
			return true, e
		}
		b, e := gamewire.GuildSearch1445CN(rows, r.Page)
		if e != nil {
			return true, e
		}
		ack(b)
		return done(false)
	case 737:
		row, e := store.GuildSearchDetail(ctx, account, role.ID, int64(r.ID), r.Name)
		if e != nil {
			return true, e
		}
		if row == nil {
			return fail(0x22)
		}
		b, e := gamewire.GuildDetail737CN(*row)
		if e != nil {
			return true, e
		}
		ack(b)
		return done(false)
	case 736:
		rows, e := store.GuildAccountCharacters(ctx, account, role.ID)
		if e != nil {
			return true, e
		}
		b, e := gamewire.GuildAccount736CN(rows)
		if e != nil {
			return true, e
		}
		ack(b)
		return done(false)
	case 365:
		p, e := store.PendingGuild(ctx, account, role.ID)
		if e != nil {
			return true, e
		}
		b, e := gamewire.GuildJoinInfo308CN(p)
		if e != nil {
			return true, e
		}
		ack([]byte{1})
		notify(308, b)
		return done(false)
	case 348:
		p, e := store.GuildProfile(ctx, account, role.ID)
		if e != nil {
			return true, e
		}
		if p != nil {
			return fail(21)
		}
		row, e := store.GuildSummary(ctx, account, role.ID, int64(r.ID), r.Name)
		if e == sql.ErrNoRows || errors.Is(e, characters.ErrGuildConflict) {
			return fail(2)
		}
		if e != nil {
			return true, e
		}
		if row.JoinType == 2 {
			return fail(18)
		}
		joined, e := store.RequestGuildJoin(ctx, account, role.ID, row.ID, r.Message, now)
		if e != nil {
			if errors.Is(e, characters.ErrGuildCooldown) {
				return fail(104)
			}
			if errors.Is(e, characters.ErrGuildConflict) {
				return fail(21)
			}
			return true, e
		}
		b, e := gamewire.GuildApply348CN(row, r.Message)
		if e != nil {
			return true, e
		}
		ack(b)
		if joined {
			p, head, hall, e := guildReadProfilePackets(ctx, store, role, server, rules, now)
			if e != nil || p == nil {
				return true, fmt.Errorf("joined guild profile unavailable: %v", e)
			}
			enter, e := gamewire.GuildEnter58CN(uint32(row.ID), uint32(role.ID), p.Guild.Name, role.Name)
			if e != nil {
				return true, e
			}
			packets = append(packets, head...)
			packets = append(packets, hall...)
			notify(58, enter)
			s.synced = true
		}
		return done(true)
	case 349:
		if e = store.CancelGuildApplication(ctx, account, role.ID, int64(r.ID)); e != nil {
			return true, e
		}
		ack([]byte{1})
		return done(true)
	case 352:
		apps, e := store.GuildApplications(ctx, account, role.ID)
		if errors.Is(e, characters.ErrGuildPermission) {
			return fail(38)
		}
		if e != nil {
			return true, e
		}
		fame := map[int64]uint32{}
		for _, a := range apps {
			items, e := store.Items(ctx, a.CharacterID)
			if e != nil {
				return true, e
			}
			v, _ := wornFameForRole567(a.CharacterID, items, a.Level)
			fame[a.CharacterID] = v
		}
		b, e := gamewire.GuildApplications352CN(apps, fame, server)
		if e != nil {
			return true, e
		}
		ack(b)
		return done(false)
	case 350, 351:
		e = store.DecideGuildJoin(ctx, account, role.ID, int64(r.ID), key, op == 350, now)
		code := uint16(0)
		if errors.Is(e, characters.ErrGuildPermission) {
			code = 38
		} else if errors.Is(e, characters.ErrGuildConflict) {
			code = 39
		} else if errors.Is(e, characters.ErrGuildCooldown) {
			code = 104
		} else if e != nil {
			return true, e
		}
		if op == 350 {
			ack(gamewire.GuildApproveReplyCN(code, r.ID, r.Server))
		} else if code == 0 {
			ack([]byte{1})
		} else {
			return fail(code)
		}
		if code == 0 && op == 350 {
			_, head, hall, e := guildReadProfilePackets(ctx, store, role, server, rules, now)
			if e != nil {
				return true, e
			}
			packets = append(packets, head...)
			packets = append(packets, hall...)
		}
		return done(code == 0)
	case 153:
		x, e := store.ExitGuildMember(ctx, account, role.ID, r.Name, key, now)
		if errors.Is(e, characters.ErrGuildPermission) {
			return fail(24)
		}
		if e == sql.ErrNoRows {
			return fail(3)
		}
		if e != nil {
			return true, e
		}
		b, e := gamewire.GuildExit153CN(x, server)
		if e != nil {
			return true, e
		}
		ack(b)
		if x.Self {
			notify(127, []byte{6})
			notify(151, nil)
			tag, e := gamewire.GuildTag283CN(uint16(role.ID), 0, "")
			if e != nil {
				return true, e
			}
			notify(283, tag)
			s.synced = false
		} else {
			n, e := gamewire.GuildExit59CN(x)
			if e != nil {
				return true, e
			}
			notify(59, n)
			_, head, hall, e := guildReadProfilePackets(ctx, store, role, server, rules, now)
			if e != nil {
				return true, e
			}
			packets = append(packets, head...)
			packets = append(packets, hall...)
		}
		return done(true)
	case 303:
		p, e := store.GuildProfile(ctx, account, role.ID)
		if e != nil {
			return true, e
		}
		if p == nil || p.Member.Rank != 1 {
			return fail(105)
		}
		if e = store.DisbandGuild(ctx, account, role.ID, p.Guild.ID, key); e != nil {
			if errors.Is(e, characters.ErrGuildPermission) || errors.Is(e, characters.ErrGuildConflict) {
				return fail(105)
			}
			return true, e
		}
		ack([]byte{1})
		notify(127, []byte{6})
		notify(289, gamewire.GuildDisband289CN(uint16(role.ID)))
		tag, e := gamewire.GuildTag283CN(uint16(role.ID), 0, "")
		if e != nil {
			return true, e
		}
		notify(283, tag)
		s.synced = false
		return done(true)
	}
	return false, nil
}
