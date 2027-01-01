package gamewire

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
	"math"
	"strings"
	"time"
	"unicode"
)

// These mutation bodies are sourced from native CN C# service and its
// CaptureParity110. Unlike C67/C1499, they still need a 567 session capture;
// keep the dispatcher opt-in and reject malformed/padded-inconsistent input.
type GuildMembershipRequest struct {
	Name, Message           string
	GuildType, Server, Page byte
	ID                      uint32
}

func GuildMembershipOpcode(op uint16) bool {
	switch op {
	case 68, 153, 156, 158, 303, 339, 347, 348, 349, 350, 351, 352, 365, 731, 733, 735, 736, 737, 1445:
		return true
	}
	return false
}
func guildReadString(b []byte, at *int, max int, allowEmpty bool) (string, error) {
	if *at < 0 || *at+4 > len(b) {
		return "", fmt.Errorf("short guild string")
	}
	n := uint64(binary.LittleEndian.Uint32(b[*at:]))
	*at += 4
	if n > uint64(max) || n > uint64(len(b)-*at) || !allowEmpty && n == 0 {
		return "", fmt.Errorf("invalid guild string length")
	}
	raw := b[*at : *at+int(n)]
	*at += int(n)
	decoded, e := simplifiedchinese.GBK.NewDecoder().Bytes(raw)
	if e != nil {
		return "", e
	}
	back, e := simplifiedchinese.GBK.NewEncoder().Bytes(decoded)
	if e != nil || !bytes.Equal(back, raw) {
		return "", fmt.Errorf("invalid GBK")
	}
	s := string(decoded)
	if strings.TrimSpace(s) != s {
		return "", fmt.Errorf("guild string has boundary whitespace")
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("guild string control character")
		}
	}
	return s, nil
}
func guildZeroPadding(b []byte) bool {
	if len(b) > 7 {
		return false
	}
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}
func ParseGuildMembershipRequest(op uint16, b []byte) (GuildMembershipRequest, error) {
	var r GuildMembershipRequest
	at := 0
	var e error
	switch op {
	case 68, 158, 303, 339, 347, 352, 365, 735, 736:
	case 156:
		r.Name, e = guildReadString(b, &at, 32, false)
	case 731:
		r.Message, e = guildReadString(b, &at, 160, false)
	case 733, 153:
		if len(b) < 5 {
			return r, fmt.Errorf("short guild action")
		}
		r.GuildType = b[0]
		at = 1
		max := 48
		if op == 733 {
			max = 64
		}
		r.Name, e = guildReadString(b, &at, max, true)
	case 1445:
		if len(b) < 6 {
			return r, fmt.Errorf("short guild list search")
		}
		r.Page = b[5]
		at = 6
		if len(b)-at >= 4 {
			r.Name, e = guildReadString(b, &at, 128, true)
		}
	case 737:
		r.Name, e = guildReadString(b, &at, 128, true)
		if e == nil && len(b)-at >= 4 {
			r.ID = binary.LittleEndian.Uint32(b[at:])
			at += 4
		}
		if e == nil && r.ID == 0 && r.Name == "" {
			return r, fmt.Errorf("missing guild detail target")
		}
	case 348:
		r.Name, e = guildReadString(b, &at, 128, true)
		if e == nil {
			r.Message, e = guildReadString(b, &at, 512, true)
		}
		if e == nil && len(b)-at >= 4 {
			r.ID = binary.LittleEndian.Uint32(b[at:])
			at += 4
		}
		if e == nil && r.ID == 0 && r.Name == "" {
			return r, fmt.Errorf("missing guild")
		}
	case 349:
		if len(b) >= 4 {
			r.ID = binary.LittleEndian.Uint32(b)
			at = 4
		}
	case 350, 351:
		if len(b) < 4 || op == 350 && len(b) < 5 {
			return r, fmt.Errorf("short application decision")
		}
		r.ID = binary.LittleEndian.Uint32(b)
		at = 4
		if r.ID == 0 {
			return r, fmt.Errorf("invalid applicant")
		}
		if op == 350 {
			r.Server = b[4]
			at = 5
		}
	default:
		return r, fmt.Errorf("unknown guild membership opcode")
	}
	if e != nil {
		return r, e
	}
	if !guildZeroPadding(b[at:]) {
		return r, fmt.Errorf("unexpected guild command suffix")
	}
	return r, nil
}
func GuildNameCheckCN(available bool) []byte {
	b := make([]byte, 16)
	if available {
		b[0] = 1
	} else {
		b[1] = 1
	}
	return b
}
func GuildActionErrorCN(code uint16) []byte { return binary.LittleEndian.AppendUint16([]byte{0}, code) }
func GuildApproveReplyCN(code uint16, target uint32, server byte) []byte {
	if code != 0 {
		b := GuildActionErrorCN(code)
		b = binary.LittleEndian.AppendUint32(b, target)
		return append(b, server)
	}
	b := binary.LittleEndian.AppendUint32([]byte{1}, target)
	return append(b, server)
}
func GuildCreate71CN(id uint32, name string) ([]byte, error) {
	return guildAppendString(binary.LittleEndian.AppendUint32(nil, id), name, 50)
}
func GuildTag283CN(actor uint16, id uint32, name string) ([]byte, error) {
	b := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint16(nil, actor), id)
	if id == 0 {
		name = ""
	}
	return guildAppendString(b, name, 256)
}
func GuildEnter58CN(id, role uint32, guild, name string) ([]byte, error) {
	b := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, id), role)
	b, e := guildAppendString(b, guild, 31)
	if e != nil {
		return nil, e
	}
	return guildAppendString(b, name, 31)
}
func GuildDisband289CN(actor uint16) []byte {
	return binary.LittleEndian.AppendUint16(make([]byte, 4), actor)
}
func GuildExit153CN(x characters.GuildExit, server byte) ([]byte, error) {
	action := byte(2)
	if x.Self {
		action = 1
	}
	b, e := guildAppendString([]byte{1, action}, x.GuildName, 50)
	if e != nil {
		return nil, e
	}
	return guildAppendString(append(b, server), x.TargetName, 50)
}
func GuildExit59CN(x characters.GuildExit) ([]byte, error) {
	if x.GuildID <= 0 || x.GuildID > math.MaxUint32 || x.TargetID <= 0 || x.TargetID > math.MaxUint32 {
		return nil, fmt.Errorf("guild identity outside native range")
	}
	action := byte(2)
	if x.Self {
		action = 1
	}
	b := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, uint32(x.GuildID)), uint32(x.TargetID))
	b = append(b, action)
	b, e := guildAppendString(b, x.GuildName, 31)
	if e != nil {
		return nil, e
	}
	return guildAppendString(b, x.TargetName, 31)
}
func GuildApply348CN(g characters.GuildSummary, message string) ([]byte, error) {
	if g.ID <= 0 || g.ID > math.MaxUint32 {
		return nil, fmt.Errorf("invalid guild")
	}
	b, e := guildAppendString(binary.LittleEndian.AppendUint32([]byte{1}, uint32(g.ID)), g.Name, 512)
	if e != nil {
		return nil, e
	}
	b, e = guildAppendString(b, message, 512)
	if e != nil {
		return nil, e
	}
	return append(b, 0, 0, 0, 0, 0), nil
}
func GuildApplications352CN(apps []characters.GuildApplication, fame map[int64]uint32, server byte) ([]byte, error) {
	b := binary.LittleEndian.AppendUint32([]byte{1}, uint32(len(apps)))
	for _, a := range apps {
		if a.CharacterID <= 0 || a.CharacterID > math.MaxUint32 {
			return nil, fmt.Errorf("invalid applicant")
		}
		var e error
		b, e = guildAppendString(binary.LittleEndian.AppendUint32(b, uint32(a.CharacterID)), a.Name, 512)
		if e != nil {
			return nil, e
		}
		b = append(b, a.Profession, a.PackedGrowth, a.Level, 0)
		b, e = guildAppendString(b, a.Message, 512)
		if e != nil {
			return nil, e
		}
		b = binary.LittleEndian.AppendUint32(b, fame[a.CharacterID])
		b = append(b, 0, server)
	}
	return b, nil
}

// Old C# N70 member overview; the 5x10 grade thresholds come directly from
// the active 567 PVF. Current player/title/funds/NPC state are persisted.
func GuildInfo70CN(p *characters.GuildProfile, h characters.GuildHallDisplay, r catalog.GuildRules, server byte, now time.Time) ([]byte, error) {
	if p == nil || p.Member.Rank < 1 || p.Member.Rank > 5 || len(p.Members) == 0 || len(p.Members) > 65535 || len(p.Ranks) != 5 || server == 0 || server > 249 {
		return nil, fmt.Errorf("invalid guild profile")
	}
	g := p.Guild
	stone := 0
	for _, n := range h.NPCs {
		if n.ID == 400001060 {
			stone = n.Level
			break
		}
	}
	level, e := r.GuildLevel(stone, g.Exp)
	if e != nil {
		return nil, e
	}
	if g.Funds < 0 || g.Funds > math.MaxUint32 || g.Crystal < 0 || g.Crystal > math.MaxUint32 || g.Mileage < 0 || g.Mileage > math.MaxUint32 || g.TodayExp < 0 || g.TodayExp > math.MaxUint32 || g.CreatedAt > math.MaxUint32 || g.JoinType < 0 || g.JoinType > 255 {
		return nil, fmt.Errorf("guild state outside native range")
	}
	var leader string
	var today uint16
	day := now.In(time.FixedZone("CN", 8*60*60)).Add(-6 * time.Hour).Format("2006-01-02")
	for _, m := range p.Members {
		if m.CharacterID == g.Leader {
			leader = m.Name
		}
		if m.SignDay == day || m.LastLogin >= now.Unix()-86400 {
			today++
		}
	}
	if leader == "" {
		return nil, fmt.Errorf("guild leader absent from roster")
	}
	b, e := guildAppendString(nil, g.Name, 50)
	if e != nil {
		return nil, e
	}
	b = append(b, byte(level), 0)
	b = binary.LittleEndian.AppendUint16(b, uint16(len(p.Members)))
	b = append(b, byte(stone))
	b, e = guildAppendString(b, g.Motto, 256)
	if e != nil {
		return nil, e
	}
	b = append(b, byte(p.Member.Rank), 1, 0)
	b = binary.LittleEndian.AppendUint32(b, g.Mark)
	b = binary.LittleEndian.AppendUint32(b, uint32(g.Funds))
	b, e = guildAppendString(b, leader, 1024)
	if e != nil {
		return nil, e
	}
	b, e = guildAppendString(b, p.Member.Title, 17)
	if e != nil {
		return nil, e
	}
	b = binary.LittleEndian.AppendUint16(b, max(1, today))
	b, e = guildAppendString(b, g.About, 256)
	if e != nil {
		return nil, e
	}
	var rankRows [168]byte
	seen := map[int]bool{}
	for _, rank := range p.Ranks {
		if rank.Rank < 1 || rank.Rank > 5 || seen[rank.Rank] {
			return nil, fmt.Errorf("invalid guild rank table")
		}
		seen[rank.Rank] = true
		at := rank.Rank * 28
		mask := rank.Mask
		if rank.Rank == 1 {
			mask = math.MaxUint32
		}
		binary.LittleEndian.PutUint32(rankRows[at:], mask)
		name, e := guildNamedBytes(rank.Name, 24)
		if e != nil {
			return nil, e
		}
		copy(rankRows[at+4:at+28], name)
	}
	b = append(b, rankRows[:]...)
	permanent := stone >= 1 || g.StatUntil > now.Unix()
	for _, benefit := range h.Benefits {
		if benefit.CharacterID == 0 && (benefit.BenefitID == 1003 || benefit.BenefitID == 1008 || benefit.BenefitID == 1013 || benefit.BenefitID == 1018 || benefit.BenefitID == 1023) {
			permanent = true
		}
	}
	if permanent {
		b = append(b, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	} else {
		b = append(b, 0)
	}
	b = binary.LittleEndian.AppendUint32(b, uint32(g.Mileage))
	b = append(b, 0)
	b = binary.LittleEndian.AppendUint32(b, g.FlagID)
	b = binary.LittleEndian.AppendUint32(b, g.AuraID)
	b = append(b, 0, 0)
	open := byte(0)
	if g.Open {
		open = 1
	}
	b = append(b, open, server)
	b = binary.LittleEndian.AppendUint32(b, g.Tags)
	b = append(b, byte(g.JoinType))
	created := g.CreatedAt
	if created <= 0 {
		created = max(1, now.Unix())
	}
	b = binary.LittleEndian.AppendUint32(b, uint32(created))
	b = binary.LittleEndian.AppendUint32(b, uint32(stone-1))
	b = binary.LittleEndian.AppendUint32(b, uint32(level))
	b = binary.LittleEndian.AppendUint64(b, uint64(g.Exp))
	b = binary.LittleEndian.AppendUint32(b, uint32(g.TodayExp))
	b = binary.LittleEndian.AppendUint32(b, uint32(g.Funds))
	b = binary.LittleEndian.AppendUint32(b, uint32(g.Crystal))
	return append(b, 0), nil
}
func GuildNPC1811CN(h characters.GuildHallDisplay) ([]byte, error) {
	if len(h.NPCs) != 8 {
		return nil, fmt.Errorf("missing guild NPC rows")
	}
	b := make([]byte, 128)
	seen := map[uint32]bool{}
	for _, n := range h.NPCs {
		if n.ID < 400001060 || n.ID > 400001067 || seen[n.ID] || n.Level < 1 {
			return nil, fmt.Errorf("invalid NPC row")
		}
		seen[n.ID] = true
		i := int(n.ID-400001060) * 16
		binary.LittleEndian.PutUint32(b[i:], n.ID)
		binary.LittleEndian.PutUint32(b[i+4:], uint32(n.Level))
		binary.LittleEndian.PutUint32(b[i+8:], uint32(min(max(0, n.Finish), math.MaxInt32)))
		binary.LittleEndian.PutUint32(b[i+12:], uint32(min(max(0, n.Contract), math.MaxInt32)))
	}
	return b, nil
}
func GuildBenefit1812CN(v characters.GuildHallBenefit) []byte {
	b := make([]byte, 12)
	binary.LittleEndian.PutUint32(b, v.BenefitID)
	binary.LittleEndian.PutUint16(b[4:], v.Value)
	binary.LittleEndian.PutUint32(b[8:], uint32(min(max(0, v.Expiry), math.MaxUint32)))
	return b
}
func GuildBenefits1813CN(h characters.GuildHallDisplay, role int64) ([]byte, error) {
	b := make([]byte, 1080)
	common, personal := 0, 0
	for _, v := range h.Benefits {
		if v.CharacterID == 0 {
			if common >= 40 {
				return nil, fmt.Errorf("guild common benefit overflow")
			}
			copy(b[common*12:], GuildBenefit1812CN(v))
			common++
		} else if v.CharacterID == role {
			if personal >= 50 {
				return nil, fmt.Errorf("guild personal benefit overflow")
			}
			copy(b[480+personal*12:], GuildBenefit1812CN(v))
			personal++
		} else {
			return nil, fmt.Errorf("foreign member benefit")
		}
	}
	return b, nil
}

func GuildSearch1445CN(rows []characters.GuildSearchRow, page byte) ([]byte, error) {
	b := binary.LittleEndian.AppendUint32([]byte{1}, uint32(len(rows)))
	b = append(b, page, byte(min(255, len(rows))))
	for _, r := range rows[:min(255, len(rows))] {
		if r.ID <= 0 || r.ID > math.MaxUint32 || r.Stone < 1 || r.Stone > 5 || r.JoinType > 2 {
			return nil, fmt.Errorf("invalid guild search row")
		}
		b = binary.LittleEndian.AppendUint32(b, uint32(r.ID))
		b = append(b, r.Stone)
		b = binary.LittleEndian.AppendUint32(b, r.Exp)
		b = binary.LittleEndian.AppendUint16(b, r.Members)
		b = binary.LittleEndian.AppendUint32(b, r.Mark)
		var e error
		b, e = guildAppendString(b, r.Name, 256)
		if e != nil {
			return nil, e
		}
		b, e = guildAppendString(b, r.Leader, 256)
		if e != nil {
			return nil, e
		}
		b, e = guildAppendString(b, r.About, 256)
		if e != nil {
			return nil, e
		}
		b = binary.LittleEndian.AppendUint32(b, r.Tags)
		open := byte(0)
		if r.Open {
			open = 1
		}
		b = append(b, r.JoinType, open)
	}
	return b, nil
}
func GuildDetail737CN(r characters.GuildSearchRow) ([]byte, error) {
	if r.ID <= 0 || r.ID > math.MaxUint32 || r.JoinType > 2 {
		return nil, fmt.Errorf("invalid guild detail")
	}
	b, e := guildAppendString(binary.LittleEndian.AppendUint32([]byte{1}, uint32(r.ID)), r.Name, 256)
	if e != nil {
		return nil, e
	}
	b = binary.LittleEndian.AppendUint16(b, r.Members)
	b, e = guildAppendString(b, r.Leader, 256)
	if e != nil {
		return nil, e
	}
	b = binary.LittleEndian.AppendUint32(b, r.Exp)
	var tags []byte
	for i := byte(0); i < 32; i++ {
		if r.Tags&(1<<i) != 0 {
			tags = append(tags, i)
		}
	}
	b = append(b, byte(len(tags)))
	b = append(b, tags...)
	b, e = guildAppendString(b, r.About, 256)
	if e != nil {
		return nil, e
	}
	b = append(b, r.JoinType)
	b = binary.LittleEndian.AppendUint32(b, r.Mark)
	b = append(b, make([]byte, 16)...)
	open := byte(0)
	if r.Open {
		open = 1
	}
	return append(b, open, 0), nil
}
func GuildJoinInfo308CN(p *characters.GuildPending) ([]byte, error) {
	if p == nil {
		return []byte{0}, nil
	}
	if p.ID <= 0 || p.ID > math.MaxUint32 {
		return nil, fmt.Errorf("invalid pending guild")
	}
	b, e := guildAppendString(binary.LittleEndian.AppendUint32([]byte{1}, uint32(p.ID)), p.Name, 512)
	if e != nil {
		return nil, e
	}
	b, e = guildAppendString(b, p.Message, 512)
	if e != nil {
		return nil, e
	}
	b = binary.LittleEndian.AppendUint32(b, uint32(p.Members))
	b = binary.LittleEndian.AppendUint32(b, p.Exp)
	b = append(b, p.JoinType)
	return guildAppendString(b, p.Leader, 256)
}
func GuildAccount736CN(rows []characters.GuildAccountCharacter) ([]byte, error) {
	n := min(len(rows), 255)
	b := []byte{1, byte(n)}
	for _, r := range rows[:n] {
		var e error
		b, e = guildAppendString(b, r.Name, 256)
		if e != nil {
			return nil, e
		}
		b, e = guildAppendString(b, r.GuildName, 256)
		if e != nil {
			return nil, e
		}
		rep := byte(0)
		if r.Representative {
			rep = 1
		}
		b = append(b, rep)
	}
	return b, nil
}
