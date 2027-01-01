package world

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"fmt"
)

const ParadoxChannel567 = 118

func InstallParadoxChannel567(a *pvf.Archive, t *ChannelTownTable, w *catalog.WorldCatalog) error {
	if a == nil || a.Snapshot().Checksum != catalog.ParadoxSource567 || t == nil || w == nil {
		return fmt.Errorf("paradox source unavailable")
	}
	cells, e := a.Tokens(ChannelInfoTablePath)
	if e != nil {
		return e
	}
	var found []string
	for _, b := range channelBlocks(pvfTokenStrings(cells), "[client channel info]", "[/client channel info]") {
		id, ok, e := channelFieldInt(b, "[channelType]")
		if e != nil {
			return e
		}
		if !ok || id != ParadoxChannel567 {
			continue
		}
		if found != nil {
			return fmt.Errorf("duplicate paradox channel")
		}
		semi, ok, e := channelFieldInt(b, "[isSemiRaid]")
		if e != nil || !ok || semi != 1 {
			return fmt.Errorf("paradox channel not semiraid")
		}
		found = append(append([]string{"[client channel info]"}, b...), "[/client channel info]")
	}
	if found == nil {
		return fmt.Errorf("no paradox channel")
	}
	rooms, e := ParseChannelRoomTokens(found, *w)
	if e != nil {
		return e
	}
	room, ok := rooms[ParadoxChannel567]
	if !ok || room.Town != 238 || room.Area != 0 {
		return fmt.Errorf("invalid paradox landing")
	}
	text, e := a.ReadText(ChannelDetailsTablePath)
	if e != nil {
		return e
	}
	d, e := parseIntegerChannelBlocks([]byte(text), "[Channel Info]", "[/Channel Info]", "[type]", "[level]", "[grow]")
	if e != nil {
		return e
	}
	ad, ok := d[ParadoxChannel567]
	if !ok || ad.Town != 238 || ad.MinimumLevel == nil || *ad.MinimumLevel != 115 || ad.MinimumGrowth != nil || ad.UnlockQuest != nil || ad.OpenEvent != nil {
		return fmt.Errorf("invalid paradox admission")
	}
	if existing, ok := t.Rooms[ParadoxChannel567]; ok && existing != room {
		return fmt.Errorf("paradox room collision")
	}
	t.Rooms[ParadoxChannel567] = room
	t.Admissions[ParadoxChannel567] = ad
	return nil
}
