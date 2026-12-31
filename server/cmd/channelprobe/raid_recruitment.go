package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/world"
)

// The local one-member party belongs to one selected character on this
// connection. It is never shared with a new selection or another channel.
type raidSession struct {
	rule      catalog.RaidRecruitment
	judgment  *catalog.MichaelaJudgment
	battle    *judgmentRun
	course    []catalog.Dungeon
	routes    map[string][]catalog.Dungeon
	countdown time.Time
	partySent bool
	roster    gamewire.RaidRoster
	readyAt   time.Time
	started   time.Time
	location  uint32
	atCamp    bool // C72 returned the squad to town, with the raid still running.
}

func (m *raidSession) partyLimit(req gamewire.RaidCreateRequest) byte {
	if req.MichaelaJudgment() {
		if m.judgment == nil {
			return 0
		}
		return byte(m.judgment.MaxParties)
	}
	switch req.Difficulty() {
	case "single", "apc", "match":
		return 1
	case "hard", "heroes":
		return m.rule.HardParties
	}
	return m.rule.Parties
}

func (m *raidSession) assign(req gamewire.RaidFormationRequest) (gamewire.RaidRoster, error) {
	r := m.roster
	limit := uint32(m.partyLimit(r.Request))
	slots := r.Request.Raid == 3 || r.Request.Raid == 13
	if r.Key == 0 || r.State != 0 || req.Actor != uint32(r.Actor) || limit == 0 {
		return r, entryDenied("请在开战前为当前角色选择队伍。")
	}
	switch {
	case req.Action == 0 && req.Party <= limit:
		if slots && req.Party != 0 {
			if r.Party != byte(req.Party) || r.PartySlot == 0 {
				r.PartySlot = byte(req.Party*10 + 1)
			}
		} else {
			r.PartySlot = 0
		}
		r.Party = byte(req.Party)
	case req.Action == 2 && slots && (req.Party == 0 ||
		req.Party/10 >= 1 && req.Party/10 <= limit && req.Party%10 >= 1 && req.Party%10 <= 4):
		r.Party, r.PartySlot = byte(req.Party/10), byte(req.Party)
	default:
		return r, entryDenied("当前模式不支持这个编队位置。")
	}
	return r, nil
}

// C650 only inspects carried tickets. Creating, moving or leaving a team
// must never debit materials or fatigue, even on a repeated request.
func (m *raidSession) ticketStatus(town *world.Session) ([]byte, error) {
	return m.ticketsAvailable(town, m.tickets())
}
func (m *raidSession) tickets() []catalog.RaidTicket {
	if m.roster.Request.MichaelaJudgment() {
		return nil
	}
	switch m.roster.Request.Difficulty() {
	case "single", "apc":
		if len(m.rule.Single) != 0 {
			return m.rule.Single
		}
	case "hard", "heroes":
		if len(m.rule.Hard) != 0 {
			return m.rule.Hard
		}
	}
	return m.rule.Normal
}
func (m *raidSession) ticketsAvailable(town *world.Session, costs []catalog.RaidTicket) ([]byte, error) {
	r := m.roster
	if r.Key == 0 || len(costs) == 0 {
		return gamewire.RaidEntryCost(r.Actor), nil
	}
	if town.Store == nil {
		return nil, entryDenied("无法查询当前角色的攻坚战入场材料。")
	}
	items, err := town.Store.Items(context.Background(), town.Role.ID)
	if err != nil {
		return nil, err
	}
	var carried uint64
	for _, cost := range costs {
		carried = 0
		for _, item := range items {
			if item.Space == 0 && item.Template == cost.Item {
				carried += uint64(item.Quantity)
			}
		}
		if carried >= uint64(cost.Count) {
			return gamewire.RaidTicketStatus(r.Actor, true, carried), nil
		}
	}
	return gamewire.RaidTicketStatus(r.Actor, false, carried), nil
}

func (m *raidSession) ownsLobby(c channel.Config, role int64, town *world.Session) bool {
	r := m.roster
	route, ok := raidRoute(c.Type)
	return ok && r.Key != 0 && r.State == 0 && town != nil && town.Transient && town.Position.Town == route.town &&
		role == town.Role.ID && role == int64(r.Actor) && r.Request.Raid == route.raid && c.ServerID <= 255 && c.ChannelID <= 255 &&
		r.Key == gamewire.RaidKey(r.Actor, byte(c.ServerID), byte(c.ChannelID))
}

// The Diregie recruiter sends C36 to the airship NPC at (727,156).
// The deck starts at Y=204. Project this NPC transfer onto the nearest
// strip below the marker and still run the normal portal and quest checks.
func (m *raidSession) lobbyLanding(c channel.Config, role int64, town *world.Session, req gamewire.AreaChange, body []byte) []byte {
	if req.Town != 228 || req.Area != 2 || req.PreviousTown != 228 || req.PreviousArea != 1 ||
		req.Flag != 5 || req.Extra != 100002895 || req.Tail != [2]byte{} || len(body) < 25 ||
		m.rule.Raid != 14 || !m.ownsLobby(c, role, town) || town.Position.Area != 1 || town.Catalog == nil {
		return body
	}
	dst := town.Catalog.Areas[catalog.AreaKey(req.Town, req.Area)]
	if dst.MapPath != "contents/2025/delezie_of_plague/town/azuremain.map" {
		return body
	}
	var y uint16
	for _, w := range dst.Walkable {
		if world.Contains(w, req.X, req.Y) {
			return body
		}
		if w[1] > int32(req.Y) && w[1] <= int32(req.Y)+64 && w[1] <= 65535 &&
			(y == 0 || uint16(w[1]) < y) && world.Contains(w, req.X, uint16(w[1])) {
			y = uint16(w[1])
		}
	}
	if y == 0 {
		return body
	}
	adjusted := bytes.Clone(body)
	binary.LittleEndian.PutUint16(adjusted[10:], y)
	return adjusted
}

// The client checks the leader and the member list against its current
// waiting area *before* sending C2089. Project the accepted town position
// into both copies of the member, even when no formation command follows.
func (m *raidSession) syncLobby(c channel.Config, role int64, town *world.Session) ([]gamewire.RaidPacket, error) {
	r := m.roster
	if !m.ownsLobby(c, role, town) {
		return nil, nil
	}
	if uint32(r.Area) == town.Position.Area {
		return nil, nil
	}
	if town.Position.Area > 65535 {
		return nil, fmt.Errorf("invalid raid lobby area %d", town.Position.Area)
	}
	r.Area = uint16(town.Position.Area)
	full, err := r.Full()
	if err != nil {
		return nil, err
	}
	m.roster = r
	return []gamewire.RaidPacket{{ID: 578, Body: full}}, nil
}

func (m *raidSession) handles(id uint16) bool {
	switch id {
	case 650, 656, 657, 661, 825, 883, 1353, 2089:
		return true
	case 166:
		return m.rule.Raid == 14 && m.roster.State == 1
	case 658:
		return m.rule.Raid == 2 || m.roster.Request.MichaelaJudgment()
	case 12:
		return m.roster.State != 0
	}
	return false
}

// Leaving an active team in a waiting room must put the character back
// where C656 is available. These are the CN recruiting room spawns.
// Never update the ordinary town save or place someone on a closed map.
func (m *raidSession) returnToRecruitment(town *world.Session) bool {
	if town == nil || !town.Transient || town.Catalog == nil || (town.Position.Area != 2 && !(m.rule.Raid == 2 && town.Position.Area == 33)) {
		return false
	}
	type lobby struct {
		town uint32
		x, y uint16
	}
	room, ok := map[byte]lobby{
		2: {57, 840, 400}, 3: {59, 1200, 145}, 6: {83, 650, 280}, 7: {98, 610, 270},
		8: {152, 1050, 220}, 11: {186, 990, 330}, 12: {205, 1150, 320},
		13: {225, 1200, 340}, 14: {228, 1324, 338}, 15: {244, 1100, 310},
	}[m.rule.Raid]
	if !ok || room.town != town.Position.Town {
		return false
	}
	pos := characters.Position{Town: room.town, Area: 1, X: room.x, Y: room.y}
	if town.Validate(pos) != nil {
		return false
	}
	town.Position = pos
	return true
}

func (m *raidSession) leave() []gamewire.RaidPacket {
	key := m.roster.Key
	active := m.roster.State != 0
	*m = raidSession{rule: m.rule, course: m.course, routes: m.routes, judgment: m.judgment}
	if m.routes != nil {
		m.course = m.routes["normal"]
	}
	if key == 0 {
		return nil
	}
	var packets []gamewire.RaidPacket
	if active {
		state := gamewire.RaidPacket{ID: 574, Body: []byte{0, 255}}
		if m.rule.Raid >= 14 {
			state.Body = []byte{0, 0, 0, 0, 255, 255, 255, 255}
		}
		if m.rule.Raid == 2 {
			state = gamewire.RaidPacket{ID: 1511, Body: []byte{0, 0, 0}}
		}
		packets = append(packets, state)
	}
	return append(packets, gamewire.RaidPacket{ID: 9, Body: gamewire.RaidDisband(key)}, gamewire.RaidPacket{ID: 578, Body: gamewire.RaidRemove(key)})
}

func (m *raidSession) handle(now time.Time, c channel.Config, home catalog.Dungeon, role characters.Role, town *world.Session, id uint16, p []byte) ([]gamewire.RaidPacket, error) {
	r := m.roster
	route, ok := raidRoute(c.Type)
	if !ok || c.ServerID == 0 || c.ServerID > 255 || c.ChannelID == 0 || c.ChannelID > 255 ||
		town == nil || !town.Transient || town.Position.Town != route.town || town.Position.Area > 65535 ||
		town.Role.ID != role.ID || role.ID < 1 || role.ID >= 65535 ||
		r.Key != 0 && (r.Actor != uint16(role.ID) || r.Request.Raid != route.raid ||
			r.Key != gamewire.RaidKey(r.Actor, byte(c.ServerID), byte(c.ChannelID))) {
		return nil, entryDenied("请在对应的攻坚频道操作。")
	}
	one := func(kind byte, code uint16, body []byte) ([]gamewire.RaidPacket, error) {
		return []gamewire.RaidPacket{{Kind: kind, ID: code, Body: body}}, nil
	}
	switch id {
	case 650:
		if _, err := gamewire.DecodeRaidQuery(p); err != nil {
			return nil, err
		}
		body, err := m.ticketStatus(town)
		if err != nil {
			return nil, err
		}
		return one(0, 585, body)
	case 825:
		body, err := r.Search(p)
		if err != nil || body == nil {
			return nil, err
		}
		return one(0, 743, body)
	case 883:
		body, err := r.Status(p)
		if err != nil {
			return nil, err
		}
		return one(1, id, body)
	case 1353:
		body, err := r.Inspection(p)
		if err != nil {
			return nil, err
		}
		return one(1, id, body)
	case 657:
		if actor, err := gamewire.DecodeRaidLeave(p); err != nil {
			return nil, err
		} else if actor != uint16(role.ID) || !bytes.Equal(p[2:], make([]byte, 6)) {
			return nil, fmt.Errorf("raid leave actor mismatch")
		}
		return append(m.leave(), gamewire.RaidPacket{Kind: 1, ID: id, Body: gamewire.RaidLeaveResponse(0)}), nil
	case 166:
		if m.rule.Raid != 14 || len(p) != 0 || r.State != 1 || m.countdown.IsZero() {
			return nil, fmt.Errorf("unexpected countdown response")
		}
		m.readyAt = m.countdown.Add(gamewire.DiregieCountdownDelay)
		return nil, nil
	case 12:
		if r.State == 0 {
			return nil, fmt.Errorf("no active raid")
		}
		if m.rule.Raid == 13 {
			packets, err := gamewire.InaePartyPackets(r, p)
			if err == nil {
				m.partySent = true
			}
			return packets, err
		}
		if m.rule.Raid < 13 {
			packets, err := gamewire.LegacyPartyPackets(r, p)
			if err == nil {
				m.partySent = true
			}
			return packets, err
		}
		if err := gamewire.ValidateMichaelaPartyCreate(p); err != nil {
			return nil, err
		}
		return one(1, id, []byte{1})
	}
	if route.raid != m.rule.Raid || m.rule.Parties == 0 {
		return nil, entryDenied("当前频道缺少攻坚队招募数据，请重新选择频道。")
	}
	if int(role.Level) < route.level {
		return nil, entryDenied(fmt.Sprintf("当前攻坚战需要达到 %d 级。", route.level))
	}
	if route.raid == 15 {
		if home.ID != 100005122 || len(home.Rooms) != 1 || !home.NoFatigue || home.MinimumFame == 0 || home.MinimumLevel == 0 {
			return nil, entryDenied("米歇尔等候地图数据不完整，暂时无法入场。")
		}
		if uint32(role.Level) < home.MinimumLevel || role.Fame < home.MinimumFame {
			return nil, entryDenied(fmt.Sprintf("米歇尔攻坚战需要 %d 级、名望 %d。当前 %d 级、名望 %d。", home.MinimumLevel, home.MinimumFame, role.Level, role.Fame))
		}
	}
	if id == 658 && r.Request.MichaelaJudgment() {
		return nil, entryDenied("请从米歇尔攻坚队等候区开始审判。")
	}
	if id == 658 || (id == 2089 && route.raid != 15) {
		return m.startSolo(now, role, town, id, p)
	}
	switch id {
	case 656:
		req, err := gamewire.DecodeRaidCreate(p)
		if err != nil || len(req.Title) >= 64 {
			return nil, entryDenied("请检查攻坚队名称和招募选项。")
		}
		if req.Raid != route.raid {
			return nil, entryDenied("攻坚队类型与当前频道不符，请重新选择频道。")
		}
		mode := req.Difficulty()
		if mode == "" {
			return nil, entryDenied("该攻坚战不支持所选难度，请重新选择。")
		}
		course := m.course
		if req.MichaelaJudgment() {
			j := m.judgment
			if j == nil || c.Type != 121 || c.Type != j.Channel || j.Home != home.ID || j.Dungeons[j.Home].ID != home.ID {
				return nil, entryDenied("请在米歇尔普通/困难/审判频道创建审判攻坚队。")
			}
			if role.Fame < j.MinimumFame || uint32(role.Level) < j.Dungeons[j.Home].MinimumLevel {
				return nil, entryDenied(fmt.Sprintf("审判模式需要 %d 级、名望 %d。", j.Dungeons[j.Home].MinimumLevel, j.MinimumFame))
			}
			// The randomized phase board has no linear solo course.
			course = nil
		} else if m.routes != nil {
			course = m.routes[mode]
			if len(course) == 0 {
				return nil, entryDenied("当前难度缺少地图或奖励数据，请选择其他难度。")
			}
		}
		if r.Key != 0 && (r.State != 0 || !bytes.Equal(req.Title, r.Request.Title) || req.Options != r.Request.Options || req.Filter != r.Request.Filter || req.Tail != r.Request.Tail) {
			return nil, entryDenied("已有攻坚队，请先离开当前攻坚队。")
		}
		if r.Key == 0 {
			actor := uint16(role.ID)
			r = gamewire.RaidRoster{Key: gamewire.RaidKey(actor, byte(c.ServerID), byte(c.ChannelID)), Request: req, Actor: actor, Name: role.Name, Profession: role.Profession, PackedGrowth: role.PackedGrowth(), Level: role.Level, Fame: role.Fame, Phase: -1, Area: uint16(town.Position.Area)}
		}
		full, err := r.Full()
		if err != nil {
			return nil, err
		}
		m.roster, m.course = r, course
		return []gamewire.RaidPacket{{ID: 578, Body: full}, {Kind: 1, ID: id, Body: gamewire.RaidCreateResponse(r.Key)}}, nil
	case 661:
		req, err := gamewire.DecodeRaidFormation(p)
		if err != nil {
			return nil, err
		}
		r, err = m.assign(req)
		if err != nil {
			return nil, err
		}
		members, err := r.Members()
		if err != nil {
			return nil, err
		}
		m.roster = r
		return []gamewire.RaidPacket{{ID: 578, Body: members}, {Kind: 1, ID: id, Body: gamewire.RaidFormationResponse(true)}}, nil
	case 2089:
		if r.Key == 0 {
			return nil, entryDenied("请先创建米歇尔攻坚队。")
		}
		req, err := gamewire.DecodeMichaelaStart(p)
		if err != nil {
			return nil, err
		}
		if r.State != 0 {
			return one(1, id, []byte{1})
		}
		r.Fame, r.Area = role.Fame, uint16(town.Position.Area)
		if r.Party == 0 {
			r.Party = 1
		}
		if r.Request.MichaelaJudgment() {
			if req.Action != 1 || c.Type != 121 || !m.waitingArea(town.Position.Area) {
				return nil, entryDenied("请在米歇尔攻坚队等候区开始审判。")
			}
			return m.startJudgment(now, r, town, home)
		}
		if len(m.course) > 0 {
			d := m.course[0]
			if role.Fame < d.MinimumFame || uint32(role.Level) < d.MinimumLevel {
				return nil, entryDenied(fmt.Sprintf("当前难度需要 %d 级、名望 %d，当前名望 %d。", d.MinimumLevel, d.MinimumFame, role.Fame))
			}
		}
		if _, err := m.checkEntry(town, home.EntryFatigue); err != nil {
			return nil, err
		}
		r.State, r.Phase = 1, 0
		packets, err := gamewire.MichaelaStartPackets(r)
		if err != nil {
			return nil, err
		}
		m.roster = r
		m.readyAt = now.Add(gamewire.MichaelaStartDelay)
		return packets, nil
	}
	return nil, fmt.Errorf("unsupported raid command %d", id)
}
