package world

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"fmt"
)

const AuctionRoomChannel567 uint32 = 110
const AuctionRoomTown567 uint32 = 223

var auctionRoomSources567 = map[string]string{
	ChannelInfoTablePath:                             "777c3e4d18364a2e387ed4c5b06d41b53b148007dd86828ca64b21d24bbbcc8a",
	ChannelDetailsTablePath:                          "ddd5f1b577e549660a1f83a57d4d2f4e1b2131f2e43608efa5f7d5433227d0ed",
	ChannelEnterableTablePath:                        "37662f257467691c56bf733439f5292da605210d9522c3f57c4f672e6a4b3dd0",
	"town/biddingtown.twn":                           "311fb0a56b36a0bec9046ca025cdeb789e70b8a18741a865ac2790d8fccab625",
	"map/semiraidbidding/town/biddingtown_seria.map": "0bf93d334ee0148211a14398bd8f41570079a8191c3bfbad0408a7e4d2b40288",
	"map/semiraidbidding/town/biddingtown_main.map":  "fb5fccb46b7409ad15fa09c895b596b2289fad03567e9ff587682cf4cab61ded",
}

// String-table ids are version-dependent, but actual map geometry and lookup
// text must match. Type8 references use Reference in Go's decoded token.
func auctionEqualTokens567(a, b []pvf.Token) bool {
	if len(a) != len(b) {
		return false
	}
	for i, x := range a {
		y := b[i]
		if x.Type != y.Type {
			return false
		}
		switch x.Type {
		case 0, 2:
			if x.Value != y.Value {
				return false
			}
		case 8:
			if x.Reference != y.Reference || x.Text != y.Text {
				return false
			}
		default:
			if x.Text != y.Text {
				return false
			}
		}
	}
	return true
}

// The physical client currently defines a non-battle room. Validate the
// original landing, two maps and gate; do not infer any auction status,
// market, party, bidding economy, or activity reward from the room itself.
func ValidateAuctionRoomObservation567(a *pvf.Archive, w *catalog.WorldCatalog, t *ChannelTownTable) (ChannelTownRoom, error) {
	var out ChannelTownRoom
	if a == nil || a.Snapshot().Checksum != catalog.EventExchangeSource567 || w == nil || t == nil {
		return out, fmt.Errorf("auction current source absent")
	}
	scripts := map[string]catalog.Script{}
	for p, h := range auctionRoomSources567 {
		s, e := catalog.ReadScript(a, p)
		if e != nil || s.SHA256 != h {
			return out, fmt.Errorf("auction source mismatch %s", p)
		}
		scripts[p] = s
	}
	var found []string
	for _, b := range channelBlocks(pvfTokenStrings(scripts[ChannelInfoTablePath].Cells), "[client channel info]", "[/client channel info]") {
		id, ok, e := channelFieldInt(b, "[channelType]")
		if e != nil {
			return out, e
		}
		if !ok || id != int(AuctionRoomChannel567) {
			continue
		}
		if found != nil {
			return out, fmt.Errorf("duplicate auction channel")
		}
		for _, tag := range []string{"[isLegion]", "[isRaid]", "[isPreRaid]", "[isSemiRaid]", "[isTeleportable]"} {
			v, ok, e := channelFieldInt(b, tag)
			if e != nil || !ok || v != 0 {
				return out, fmt.Errorf("not a non-battle auction room: %s", tag)
			}
		}
		found = append(append([]string{"[client channel info]"}, b...), "[/client channel info]")
	}
	if found == nil {
		return out, fmt.Errorf("missing auction room")
	}
	rooms, e := ParseChannelRoomTokens(found, *w)
	if e != nil {
		return out, e
	}
	room, ok := rooms[AuctionRoomChannel567]
	if !ok || room.Town != AuctionRoomTown567 || room.Area != 0 || room.X != 565 || room.Y != 234 || t.Rooms[AuctionRoomChannel567] != room {
		return out, fmt.Errorf("auction landing mismatch")
	}
	ad, ok := t.Admissions[AuctionRoomChannel567]
	if !ok || ad.MinimumLevel == nil || *ad.MinimumLevel != 115 || ad.MinimumGrowth != nil || ad.UnlockQuest != nil || ad.OpenEvent != nil || ad.Town != 0 && ad.Town != AuctionRoomTown567 {
		return out, fmt.Errorf("auction existing admission mismatch")
	}
	raw := scripts["town/biddingtown.twn"].Cells
	for i, path := range []string{"map/semiraidbidding/town/biddingtown_seria.map", "map/semiraidbidding/town/biddingtown_main.map"} {
		row, ok := w.Areas[catalog.AreaKey(AuctionRoomTown567, uint32(i))]
		if !ok || row.MapPath != path || row.MinimumLevel != 1 || len(row.Walkable) == 0 || !auctionEqualTokens567(row.Map.Cells, scripts[path].Cells) {
			return out, fmt.Errorf("auction map differs %d", i)
		}
		var area []pvf.Token
		for j, v := range raw {
			if v.Text != "[area]" || j+1 >= len(raw) || raw[j+1].Type != 0 || int(raw[j+1].Value) != i {
				continue
			}
			for k := j + 1; k < len(raw); k++ {
				if raw[k].Text == "[/area]" {
					area = raw[j+1 : k]
					break
				}
			}
		}
		if !auctionEqualTokens567(row.Definition, area) {
			return out, fmt.Errorf("auction area differs %d", i)
		}
		linked := false
		for _, portal := range row.Portals {
			linked = linked || portal.Town == AuctionRoomTown567 && portal.Area == uint32(1-i)
		}
		if !linked {
			return out, fmt.Errorf("auction portal absent %d", i)
		}
	}
	return room, nil
}
