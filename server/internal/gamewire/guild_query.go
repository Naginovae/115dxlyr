package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
	"math"
	"time"
)

// C67 and C1499 request bodies are evidenced by six independent local
// 56.7.15 sessions: C67 empty, C1499 eight bytes {1,0,1,0,0,0,0,0}.
// Replies below follow the old CN Guild service and match its recorded
// response lengths. Do not enable them for another client build.
func GuildReadQuery567(op uint16, b []byte) bool {
	return op == 67 && len(b) == 0 ||
		op == 140 && bytes.Equal(b, make([]byte, 16)) ||
		op == 1498 && bytes.Equal(b, []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}) ||
		op == 1499 && bytes.Equal(b, []byte{1, 0, 1, 0, 0, 0, 0, 0})
}
func guildNamedBytes(text string, maxExclusive int) ([]byte, error) {
	var out []byte
	for _, r := range text {
		b, e := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(string(r)))
		if e != nil || bytes.IndexByte(b, 0) >= 0 {
			return nil, fmt.Errorf("guild GBK text invalid")
		}
		if len(out)+len(b) >= maxExclusive {
			break
		}
		out = append(out, b...)
	}
	return out, nil
}
func guildAppendString(out []byte, text string, maxExclusive int) ([]byte, error) {
	b, e := guildNamedBytes(text, maxExclusive)
	if e != nil {
		return nil, e
	}
	return append(binary.LittleEndian.AppendUint32(out, uint32(len(b))), b...), nil
}
func guildAppendRaw(out, raw []byte, maxExclusive int) ([]byte, error) {
	v, e := simplifiedchinese.GBK.NewDecoder().Bytes(raw)
	if e != nil {
		return nil, e
	}
	back, e := simplifiedchinese.GBK.NewEncoder().Bytes(v)
	if e != nil || !bytes.Equal(back, raw) {
		return nil, fmt.Errorf("invalid guild explorer name bytes")
	}
	return guildAppendString(out, string(v), maxExclusive)
}
func GuildMemberGradeCN(rank int) ([]byte, error) {
	if rank < 1 || rank > 5 {
		return nil, fmt.Errorf("invalid guild grade")
	}
	return []byte{byte(rank)}, nil
}

// GuildMembers67CN encodes the source-backed C67 reply. Guild information,
// actual member metadata, current equipment fame and the weekly goal come
// from the caller's saved profile/current catalog, not invented test values.
func GuildMembers67CN(p *characters.GuildProfile, server byte, online map[int64]byte, fame map[int64]uint32, aim uint32, now time.Time) ([]byte, error) {
	if p == nil {
		return []byte{0, 1, 0}, nil
	}
	if p.Guild.ID <= 0 || p.Guild.ID > math.MaxUint32 || server == 0 || server > 249 || len(p.Members) > 65535 || aim == 0 {
		return nil, fmt.Errorf("invalid guild profile")
	}
	out := binary.LittleEndian.AppendUint32([]byte{1}, uint32(p.Guild.ID))
	var err error
	out, err = guildAppendString(out, p.Guild.Name, 31)
	if err != nil {
		return nil, err
	}
	count := uint16(len(p.Members))
	out = binary.LittleEndian.AppendUint16(out, count)
	out = binary.LittleEndian.AppendUint16(out, count)
	day := now.In(time.FixedZone("CN", 8*60*60)).Add(-6 * time.Hour).Format("2006-01-02")
	// Native 1454835a6 resolves each row's actor pointer using name and
	// selector; 1444aabde explicitly permits zero for the local-name lookup.
	// The actor's independent server field (+0x620) need not match the
	// transport namespace. Bind only the authenticated profile's own unique
	// online name to the local actor, not other members or remote identities.
	ownName, err := guildNamedBytes(p.Member.Name, 31)
	if err != nil {
		return nil, err
	}
	ownMatches := 0
	for _, m := range p.Members {
		name, e := guildNamedBytes(m.Name, 31)
		if e != nil {
			return nil, e
		}
		if len(ownName) != 0 && bytes.Equal(name, ownName) {
			ownMatches++
		}
	}
	for _, m := range p.Members {
		if m.CharacterID <= 0 || m.CharacterID > math.MaxUint32 || m.GuildID != p.Guild.ID || m.Rank < 1 || m.Rank > 5 || m.WeeklyContrib < 0 || m.WeeklyContrib > math.MaxUint32 || m.TotalContrib < 0 || m.TotalContrib > math.MaxUint32 {
			return nil, fmt.Errorf("invalid guild member")
		}
		out = binary.LittleEndian.AppendUint32(out, uint32(m.CharacterID))
		out, err = guildAppendString(out, m.Name, 31)
		if err != nil {
			return nil, err
		}
		out, err = guildAppendString(out, m.Memo, 21)
		if err != nil {
			return nil, err
		}
		out = binary.LittleEndian.AppendUint16(out, uint16(m.Level))
		rep := byte(0)
		if m.Representative {
			rep = 1
		}
		ch := byte(255)
		if v, ok := online[m.CharacterID]; ok {
			ch = v
		}
		out = append(out, m.Profession, m.PackedGrowth, byte(m.Rank), rep, ch, 0, 0, 0)
		out = binary.LittleEndian.AppendUint32(out, 0)
		last := m.LastLogin
		if last <= 0 {
			last = max(1, now.Unix())
		}
		out = binary.LittleEndian.AppendUint64(out, uint64(last))
		out = append(out, 0)
		out, err = guildAppendRaw(out, m.ExplorerName, 31)
		if err != nil {
			return nil, err
		}
		signed := byte(0)
		if m.SignDay == day {
			signed = 1
		}
		selector := server
		memberName, e := guildNamedBytes(m.Name, 31)
		if e != nil {
			return nil, e
		}
		if m.CharacterID == p.Member.CharacterID && p.Member.GuildID == p.Guild.ID && ownMatches == 1 && bytes.Equal(memberName, ownName) && len(online) == 1 && ch != 255 {
			selector = 0
		}
		out = append(out, signed, selector, 0, 0)
		out = binary.LittleEndian.AppendUint32(out, uint32(m.WeeklyContrib))
		out = binary.LittleEndian.AppendUint32(out, uint32(m.TotalContrib))
		out = binary.LittleEndian.AppendUint32(out, max(100, aim))
		out = append(out, 0, 0)
		out = binary.LittleEndian.AppendUint32(out, fame[m.CharacterID])
		out = binary.LittleEndian.AppendUint32(out, 0)
	}
	return out, nil
}

// GuildMembers140CN is the all-member query. The current reader's tail
// (1454836de/1454836f3) consumes the additional raw eight bytes only for
// 140/141, matching the old native builder; failures keep the same shape.
func GuildMembers140CN(p *characters.GuildProfile, server byte, online map[int64]byte, fame map[int64]uint32, aim uint32, now time.Time) ([]byte, error) {
	b, e := GuildMembers67CN(p, server, online, fame, aim, now)
	if e != nil || p == nil {
		return b, e
	}
	return binary.LittleEndian.AppendUint64(b, 0), nil
}

// Current 56.7.15 S1498 reader at 1454820d0 consumes precisely 116 raw
// bytes following the dispatcher's success byte (145482105/14548210f).
// Only the actual current ranking is supplied. Historical month snapshots
// are unavailable, and must never be filled by copying the current rank.
func GuildRanking1498CN(id int64, r *characters.GuildRanking) ([]byte, error) {
	if id <= 0 || id > math.MaxUint32 {
		return nil, fmt.Errorf("invalid guild ranking identity")
	}
	b := make([]byte, 117)
	b[0] = 1
	put := func(at int, v uint32) { binary.LittleEndian.PutUint32(b[1+at:], v) }
	put(0, uint32(id))
	if r == nil {
		return b, nil
	}
	if r.ID != id || r.Rank <= 0 || r.Score < 0 || math.IsNaN(float64(r.Score)) || math.IsInf(float64(r.Score), 0) {
		return nil, fmt.Errorf("invalid current guild ranking")
	}
	put(12, uint32(r.Rank))
	put(16, math.Float32bits(r.Score))
	// Both legacy UI breakdown blocks are populated from the same existing
	// source-derived current-score component calculation, not invented data.
	for _, x := range []struct {
		at, other int
		value     float32
	}{
		{28, 52, r.MemberCountScore}, {32, 56, r.WeeklyActiveScore}, {36, 60, r.DungeonProgressScore},
		{76, 96, r.ExplorerLevelScore}, {80, 100, r.PvpLevelScore}, {92, 112, r.WeeklyContribScore},
	} {
		if x.value < 0 || math.IsNaN(float64(x.value)) || math.IsInf(float64(x.value), 0) {
			return nil, fmt.Errorf("invalid guild ranking component")
		}
		put(x.at, math.Float32bits(x.value))
		put(x.other, math.Float32bits(x.value))
	}
	return b, nil
}

// GuildRanking1499CN is the observed top-three query only. Other page/search
// types have not been observed on the target build.
func GuildRanking1499CN(all []characters.GuildRanking) ([]byte, error) {
	count := min(3, len(all))
	out := []byte{1, 1}
	out = binary.LittleEndian.AppendUint16(out, uint16(min(len(all), 65535)))
	out = binary.LittleEndian.AppendUint16(out, uint16(count))
	for i := 0; i < count; i++ {
		r := all[i]
		if r.ID <= 0 || r.ID > math.MaxUint32 || r.Rank != int32(i+1) || r.Score < 0 || math.IsNaN(float64(r.Score)) || math.IsInf(float64(r.Score), 0) {
			return nil, fmt.Errorf("invalid guild ranking")
		}
		var row [84]byte
		binary.LittleEndian.PutUint32(row[0:], uint32(r.ID))
		binary.LittleEndian.PutUint32(row[4:], uint32(r.Rank))
		binary.LittleEndian.PutUint32(row[8:], math.Float32bits(r.Score))
		row[12] = 1
		binary.LittleEndian.PutUint32(row[16:], r.Mark)
		name, e := guildNamedBytes(r.Name, 27)
		if e != nil {
			return nil, e
		}
		copy(row[20:47], name)
		leader, e := guildNamedBytes(r.Leader, 31)
		if e != nil {
			return nil, e
		}
		copy(row[47:78], leader)
		binary.LittleEndian.PutUint16(row[78:], r.MemberCount)
		out = append(out, row[:]...)
	}
	return out, nil
}
