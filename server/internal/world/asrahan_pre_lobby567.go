package world

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"fmt"
)

const AsrahanPreChannel567 = 92

type AsrahanPreLobby567 struct {
	Dungeon, Fame       uint32
	Recruiting, Waiting ChannelTownRoom
}

func nativeInt567(c []pvf.Token, tag string, n int) ([]int32, error) {
	var out []int32
	for i, t := range c {
		if t.Type != 3 || t.Text != tag {
			continue
		}
		if out != nil || i+n >= len(c) {
			return nil, fmt.Errorf("invalid duplicate/missing %s", tag)
		}
		out = make([]int32, n)
		for j := 0; j < n; j++ {
			x := c[i+1+j]
			if x.Type != 0 {
				return nil, fmt.Errorf("invalid %s value", tag)
			}
			out[j] = x.Value
		}
	}
	if out == nil {
		return nil, fmt.Errorf("missing %s", tag)
	}
	return out, nil
}
func nativeBlock567(c []pvf.Token, open, close, idTag string, id int32) ([]pvf.Token, error) {
	var out []pvf.Token
	start := -1
	for i, t := range c {
		if t.Type != 3 {
			continue
		}
		if t.Text == open {
			if start >= 0 {
				return nil, fmt.Errorf("nested %s", open)
			}
			start = i + 1
		}
		if t.Text == close && start >= 0 {
			block := c[start:i]
			if vals, e := nativeInt567(block, idTag, 1); e == nil && vals[0] == id {
				if out != nil {
					return nil, fmt.Errorf("duplicate block")
				}
				out = block
			}
			start = -1
		}
	}
	if out == nil {
		return nil, fmt.Errorf("missing block %s:%d", idTag, id)
	}
	return out, nil
}
func equalInts567(a []int32, b ...int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i, v := range a {
		if v != b[i] {
			return false
		}
	}
	return true
}

// Only expose the authenticated source-authored recruitment lobby. This is
// not a simulated Asrahan battle, does not supply an entry counter/reward, and
// must not be enabled in production pending real client observation.
func InstallAsrahanPreLobby567(a *pvf.Archive, w *catalog.WorldCatalog, t *ChannelTownTable) (AsrahanPreLobby567, error) {
	var out AsrahanPreLobby567
	if a == nil || w == nil || t == nil || a.Snapshot().Checksum != w.Source.Checksum {
		return out, fmt.Errorf("asrahan lobby sources mismatch")
	}
	cos, e := a.Tokens("contents/2024/asrahanpre/etc/asrahanpre.cos")
	if e != nil {
		return out, e
	}
	dungeon, e := nativeInt567(cos, "[incount dungeon index]", 1)
	if e != nil || !equalInts567(dungeon, 100003689) {
		return out, fmt.Errorf("asrahan dungeon mismatch")
	}
	level, e := nativeInt567(cos, "[recommand level for client]", 1)
	if e != nil || !equalInts567(level, 110) {
		return out, fmt.Errorf("asrahan level mismatch")
	}
	recruit, e := nativeInt567(cos, "[recruiting area]", 4)
	if e != nil || !equalInts567(recruit, 185, 1, 700, 280) {
		return out, fmt.Errorf("asrahan recruitment mismatch")
	}
	wait, e := nativeInt567(cos, "[party waiting area]", 4)
	if e != nil || !equalInts567(wait, 185, 2, 600, 200) {
		return out, fmt.Errorf("asrahan waiting mismatch")
	}
	ct, e := a.Tokens("etc/channeltownlist.cos")
	if e != nil {
		return out, e
	}
	block, e := nativeBlock567(ct, "[channel info]", "[/channel info]", "[channel index]", 92)
	if e != nil {
		return out, e
	}
	town, e := nativeInt567(block, "[town index]", 1)
	if e != nil || !equalInts567(town, 185) {
		return out, fmt.Errorf("asrahan current channel-to-town mismatch")
	}
	anti, e := a.Tokens("etc/dungeonetc/antievilinfo.etc")
	if e != nil {
		return out, e
	}
	block, e = nativeBlock567(anti, "[specific info]", "[/specific info]", "[dungeon index]", dungeon[0])
	if e != nil {
		return out, e
	}
	ch, e := nativeInt567(block, "[channel kind]", 1)
	if e != nil || !equalInts567(ch, 92) {
		return out, fmt.Errorf("asrahan antievil channel mismatch")
	}
	fame, e := nativeInt567(block, "[channel enter min fame]", 1)
	if e != nil || !equalInts567(fame, 26633) {
		return out, fmt.Errorf("asrahan minimum fame mismatch")
	}
	old, ok := t.Rooms[92]
	ad, yes := t.Admissions[92]
	if !ok || !yes || old.Town != 185 || old.Area != 0 || ad.OpenEvent == nil || *ad.OpenEvent != 590 || ad.UnlockQuest != nil || ad.MinimumGrowth != nil || (ad.MinimumLevel != nil && *ad.MinimumLevel != 110) {
		return out, fmt.Errorf("asrahan client channel source mismatch")
	}
	for _, place := range [][]int32{recruit, wait} {
		r, ok := w.Areas[catalog.AreaKey(uint32(place[0]), uint32(place[1]))]
		if !ok || r.MinimumLevel != 110 || !worldAreaWalkable(r, uint16(place[2]), uint16(place[3])) {
			return out, fmt.Errorf("asrahan authored place not walkable")
		}
		if q, err := r.EntryQuest(w.Source.Format); err != nil || q != 0 {
			return out, fmt.Errorf("asrahan place additional quest unsupported")
		}
	}
	out = AsrahanPreLobby567{Dungeon: uint32(dungeon[0]), Fame: uint32(fame[0]), Recruiting: ChannelTownRoom{92, 185, 1, 700, 280}, Waiting: ChannelTownRoom{92, 185, 2, 600, 200}}
	min := 110
	ad.MinimumLevel = &min
	ad.Town = 185
	t.Admissions[92] = ad
	t.Rooms[92] = out.Recruiting
	return out, nil
}
