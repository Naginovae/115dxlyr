package world

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"fmt"
)

const EngravedChannel567 = 127

// Join only the original type127 metadata into an already loaded table. It
// does not create a directory row, server id or channel number.
func InstallEngravedChannel567(a *pvf.Archive, w *catalog.WorldCatalog, t *ChannelTownTable) error {
	if a == nil || a.Snapshot().Checksum != catalog.LateQuestResourceSource || w == nil || t == nil || t.Rooms == nil || t.Admissions == nil {
		return fmt.Errorf("engraved channel source absent")
	}
	cells, e := a.Tokens(ChannelInfoTablePath)
	if e != nil {
		return e
	}
	var found []string
	for _, b := range channelBlocks(pvfTokenStrings(cells), "[client channel info]", "[/client channel info]") {
		id, ok, er := channelFieldInt(b, "[channelType]")
		if er != nil {
			return er
		}
		if ok && id == EngravedChannel567 {
			if found != nil {
				return fmt.Errorf("duplicate engraved channel")
			}
			semi, ok, er := channelFieldInt(b, "[isSemiRaid]")
			if er != nil || !ok || semi != 1 {
				return fmt.Errorf("engraved semi raid type")
			}
			found = append(append([]string{"[client channel info]"}, b...), "[/client channel info]")
		}
	}
	if found == nil {
		return fmt.Errorf("engraved channel absent in client source")
	}
	rooms, e := ParseChannelRoomTokens(found, *w)
	if e != nil {
		return e
	}
	r, ok := rooms[EngravedChannel567]
	if !ok || r.Town != 253 || r.Area != 0 {
		return fmt.Errorf("engraved source landing mismatch")
	}
	detail, e := a.ReadText(ChannelDetailsTablePath)
	if e != nil {
		return e
	}
	d, e := parseIntegerChannelBlocks([]byte(detail), "[Channel Info]", "[/Channel Info]", "[type]", "[level]", "[grow]")
	if e != nil {
		return e
	}
	ad, ok := d[EngravedChannel567]
	if !ok || ad.Town != 253 || ad.MinimumLevel == nil || *ad.MinimumLevel != 115 || ad.MinimumGrowth != nil || ad.UnlockQuest != nil || ad.OpenEvent != nil {
		return fmt.Errorf("engraved source level mismatch")
	}
	if _, ok = t.Rooms[EngravedChannel567]; ok {
		return fmt.Errorf("engraved room collision")
	}
	if _, ok = t.Admissions[EngravedChannel567]; ok {
		return fmt.Errorf("engraved admission collision")
	}
	t.Rooms[EngravedChannel567] = r
	t.Admissions[EngravedChannel567] = ad
	return nil
}
