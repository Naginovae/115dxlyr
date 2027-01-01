package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
	"strings"
)

func socialDString(b []byte, x []byte) []byte {
	b = binary.LittleEndian.AppendUint32(b, uint32(len(x)))
	return append(b, x...)
}
func readSocialString(b []byte, at *int, max int) ([]byte, error) {
	if *at < 0 || *at+4 > len(b) {
		return nil, fmt.Errorf("truncated social string")
	}
	n := int(binary.LittleEndian.Uint32(b[*at:]))
	*at += 4
	if n < 0 || n > max || n > len(b)-*at {
		return nil, fmt.Errorf("invalid social string length")
	}
	v := append([]byte(nil), b[*at:*at+n]...)
	*at += n
	return v, nil
}
func socialName(x []byte) (string, error) {
	v, e := simplifiedchinese.GBK.NewDecoder().Bytes(x)
	if e != nil {
		return "", e
	}
	return strings.TrimRight(string(v), "\x00 "), nil
}
func DecodeSocialWhisper(b []byte) (string, []byte, error) {
	if len(b) < 16 || b[0] != 38 {
		return "", nil, fmt.Errorf("invalid whisper request")
	}
	at := 7
	msg, e := readSocialString(b, &at, 512)
	if e != nil || len(msg) == 0 {
		return "", nil, fmt.Errorf("empty whisper")
	}
	target, e := readSocialString(b, &at, 128)
	if e != nil {
		return "", nil, e
	}
	name, e := socialName(target)
	return name, msg, e
}
func SocialWhisper(speaker, session string, text []byte) ([]byte, error) {
	a, e := characters.EncodeName(speaker)
	if e != nil {
		return nil, e
	}
	n, e := characters.EncodeName(session)
	if e != nil {
		return nil, e
	}
	if len(a) == 0 || len(n) == 0 || len(text) == 0 || len(text) > 512 {
		return nil, fmt.Errorf("invalid social whisper")
	}
	b := socialDString([]byte{38, 0}, a)
	b = append(b, 250)
	b = socialDString(b, text)
	b = socialDString(b, a)
	b = socialDString(b, n)
	b = append(b, 0)
	return append(b, make([]byte, (16-len(b)%16)%16)...), nil
}
func DecodeFriendFields(op uint16, b []byte) ([]string, error) {
	at := 0
	if op == 1434 {
		if len(b) == 0 {
			return nil, fmt.Errorf("empty friend request")
		}
		at = 1
	}
	a, e := readSocialString(b, &at, 128)
	if e != nil {
		return nil, e
	}
	fields := [][]byte{a}
	if op == 1431 {
		a, e = readSocialString(b, &at, 128)
		if e == nil {
			fields = append(fields, a)
		}
		if at < len(b) {
			at++
			a, e = readSocialString(b, &at, 128)
			if e == nil {
				fields = append(fields, a)
			}
		}
	}
	if op == 1432 && at < len(b) {
		at++
		a, e = readSocialString(b, &at, 128)
		if e == nil {
			fields = append(fields, a)
		}
	}
	var names []string
	for _, x := range fields {
		n, e := socialName(x)
		if e != nil {
			return nil, e
		}
		if n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}

type SocialFriendRow struct {
	Role     characters.Role
	Server   byte
	Channel  uint16
	Club     string
	Fame     uint32
	Outgoing bool
	Expires  uint32
}

func SocialFriendList(rows []SocialFriendRow) ([]byte, error) {
	if len(rows) > 200 {
		return nil, fmt.Errorf("friend limit")
	}
	b := []byte{byte(len(rows))}
	for _, r := range rows {
		name, e := characters.EncodeName(r.Role.Name)
		if e != nil || len(name) == 0 || len(name) > 16 {
			return nil, fmt.Errorf("invalid friend name")
		}
		club, e := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(r.Club))
		if e != nil {
			return nil, e
		}
		b = append(b, 0, 0, r.Server)
		b = socialDString(b, name)
		b = append(b, r.Role.Level, r.Role.Profession, r.Role.Growth)
		b = binary.LittleEndian.AppendUint16(b, r.Channel)
		b = socialDString(b, name)
		b = socialDString(b, club)
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = append(b, 0, r.Server, 0)
		b = binary.LittleEndian.AppendUint32(b, 0)
		b = binary.LittleEndian.AppendUint32(b, r.Fame)
		b = append(b, 0)
		b = binary.LittleEndian.AppendUint32(b, 0)
	}
	return b, nil
}
func SocialFriendRequests(rows []SocialFriendRow) ([]byte, error) {
	if len(rows) > 200 {
		return nil, fmt.Errorf("friend request limit")
	}
	b := []byte{byte(len(rows))}
	for _, r := range rows {
		name, e := characters.EncodeName(r.Role.Name)
		if e != nil || len(name) == 0 || len(name) > 16 {
			return nil, fmt.Errorf("invalid friend name")
		}
		club, e := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(r.Club))
		if e != nil {
			return nil, e
		}
		dir := byte(0)
		if r.Outgoing {
			dir = 1
		}
		b = append(b, dir)
		b = socialDString(b, name)
		b = socialDString(b, club)
		b = binary.LittleEndian.AppendUint32(b, r.Expires)
		b = append(b, r.Role.Level)
		b = socialDString(b, name)
		b = binary.LittleEndian.AppendUint16(b, max(1, r.Channel))
		b = append(b, r.Role.Profession, r.Role.Growth)
		b = binary.LittleEndian.AppendUint32(b, r.Fame)
		b = append(b, 0)
	}
	return b, nil
}

type SocialPartyOptions struct {
	Title       []byte
	Capacity    byte
	Info        uint32
	NativeByte5 byte
	NativeWord6 uint16
	NativeByte8 byte
	ModeValue   uint16
	Filters     [8]byte
	Selection   uint32
	Variant     byte
}

func DecodeSocialPartyCreate(b []byte) (SocialPartyOptions, error) {
	var out SocialPartyOptions
	if len(b) < 32 || len(b)%16 != 0 || b[0] != 0 {
		return out, fmt.Errorf("invalid ordinary party create")
	}
	n := int(binary.LittleEndian.Uint32(b[2:]))
	if n < 0 || n >= 64 || len(b) != ((40+n+15)/16*16) || 6+n+34 > len(b) {
		return out, fmt.Errorf("invalid ordinary party title")
	}
	x := b[6+n:]
	if x[0] < 1 || x[0] > 4 || x[9] != 0 {
		return out, fmt.Errorf("not ordinary human party")
	}
	out.Title = append([]byte(nil), b[6:6+n]...)
	if bytes.HasPrefix(out.Title, []byte("#")) {
		return out, fmt.Errorf("not ordinary party title")
	}
	out.Capacity = x[0]
	out.Info = binary.LittleEndian.Uint32(x[1:])
	out.NativeByte5 = x[5]
	out.NativeWord6 = binary.LittleEndian.Uint16(x[6:])
	out.NativeByte8 = x[8]
	out.ModeValue = binary.LittleEndian.Uint16(x[10:])
	copy(out.Filters[:], x[12:20])
	out.Selection = binary.LittleEndian.Uint32(x[24:])
	out.Variant = x[28]
	return out, nil
}

type SocialPartyMember struct {
	Seat        byte
	Actor       uint16
	Used, Limit uint16
}

func SocialPartyRoster(id uint16, server, channel byte, opt SocialPartyOptions, members []SocialPartyMember, leader byte) ([]byte, error) {
	if id == 0 || id == 65535 || opt.Capacity < 1 || opt.Capacity > 4 || len(members) == 0 || len(members) > int(opt.Capacity) || len(opt.Title) >= 64 {
		return nil, fmt.Errorf("invalid ordinary party roster")
	}
	out := make([]byte, 93+34*len(members))
	binary.LittleEndian.PutUint16(out, 1)
	binary.LittleEndian.PutUint16(out[2:], 9999)
	binary.LittleEndian.PutUint16(out[4:], id)
	out[6], out[7] = server, channel
	d := out[12:]
	d[3] = opt.Capacity
	binary.LittleEndian.PutUint32(d[4:], opt.Info)
	d[8] = opt.NativeByte5
	binary.LittleEndian.PutUint16(d[9:], opt.NativeWord6)
	d[11] = opt.NativeByte8
	binary.LittleEndian.PutUint16(d[13:], opt.ModeValue)
	copy(d[29:], opt.Filters[:])
	binary.LittleEndian.PutUint32(d[45:], opt.Selection)
	d[49] = opt.Variant
	at := 70
	out[at] = byte(len(members))
	at++
	seen := map[byte]bool{}
	hasLeader := false
	for _, m := range members {
		if m.Actor == 0 || m.Actor == 65535 || m.Seat >= opt.Capacity || seen[m.Seat] || m.Used > m.Limit {
			return nil, fmt.Errorf("invalid human party seat")
		}
		seen[m.Seat] = true
		hasLeader = hasLeader || m.Seat == leader
		out[at] = m.Seat
		binary.LittleEndian.PutUint16(out[at+1:], m.Actor)
		at += 34
	}
	if !hasLeader {
		return nil, fmt.Errorf("party leader absent")
	}
	out[at+2] = leader
	route := len(out) - 1
	binary.LittleEndian.PutUint32(out[route-4:], uint32(len(members)))
	b := append([]byte(nil), out[:route]...)
	for _, m := range members {
		b = binary.LittleEndian.AppendUint16(b, m.Used)
		b = binary.LittleEndian.AppendUint16(b, m.Limit)
	}
	b = append(b, out[route:]...)
	return bytes.Join([][]byte{b[:14], binary.LittleEndian.AppendUint32(nil, uint32(len(opt.Title))), opt.Title, b[14:]}, nil), nil
}
func SocialPartyDisband(id uint16, server, channel byte) []byte {
	b := make([]byte, 12)
	binary.LittleEndian.PutUint16(b, 1)
	binary.LittleEndian.PutUint16(b[2:], 9999)
	binary.LittleEndian.PutUint16(b[4:], id)
	b[6], b[7], b[9] = server, channel, 3
	return b
}
func SocialPartyInvite(actor uint16, fame uint32, revive uint32, req []byte) ([]byte, error) {
	if len(req) != 16 && len(req) != 20 || req[2] != 0 {
		return nil, fmt.Errorf("invalid party invitation")
	}
	b := make([]byte, 34)
	binary.LittleEndian.PutUint16(b, actor)
	binary.LittleEndian.PutUint32(b[3:], revive)
	binary.LittleEndian.PutUint32(b[24:], fame)
	copy(b[28:32], req[11:15])
	b[32] = req[15]
	b[33] = 2
	if len(req) == 20 {
		b[33] = req[16]
	}
	return b, nil
}
func SocialPartyAnswerAck(actor uint16) []byte {
	b := make([]byte, 4)
	b[0] = 1
	binary.LittleEndian.PutUint16(b[1:], actor)
	return b
}
func SocialPartyDecline(actor uint16, decision uint32) []byte {
	b := make([]byte, 7)
	binary.LittleEndian.PutUint16(b, actor)
	binary.LittleEndian.PutUint32(b[3:], decision)
	return b
}
