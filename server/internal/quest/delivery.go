package quest

import (
	"context"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
)

func (s *Session) roadMaterialProgress(q uint16) ([]Packet, error) {
	ctx, src := context.Background(), s.Catalog.Source.Checksum
	states, err := s.Store.Quests(ctx, s.Role.ID, src)
	if err != nil {
		return nil, err
	}
	for _, state := range states {
		if state.ID != q || state.Status != "accepted" {
			continue
		}
		items, err := s.Store.Items(ctx, s.Role.ID)
		if err != nil {
			return nil, err
		}
		left := uint32(1)
		for _, it := range items {
			if it.Space == 0 && it.Template == catalog.RoadQuestItem && it.Quantity > 0 {
				left = 0
				break
			}
		}
		if left == 0 && state.Remaining != 0 {
			if err := s.Store.ProgressQuest(ctx, s.Role.ID, q, src); err != nil {
				return nil, err
			}
		}
		body := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint16([]byte{1}, q), left)
		return []Packet{{"primeval_road_material_progress", 1, 33, body}}, nil
	}
	return nil, fmt.Errorf("primeval road delivery quest not accepted")
}

// The CN journal offers the completed Road quest in Seria and the Hall
// even though its original issuer remains in the Cradle. Only the observed
// journal submission may use this path, never acceptance or auto-progress.
func (s *Session) roadJournalSubmission(d catalog.QuestDefinition, p []byte) bool {
	if d.ID != catalog.PrimevalRoadMaterialQuest || !d.PrimevalRoadActive() ||
		(d.Kind != "[seek n meet npc]" && !d.RoadSeeking567()) || len(p) != 16 || binary.LittleEndian.Uint16(p[6:]) != 1 ||
		s.InDungeon || s.World == nil || s.World.Transient || s.World.Role.ID != s.Role.ID || s.Role.ID <= 0 {
		return false
	}
	pos := s.World.Position
	return pos.Town == 38 && pos.Area == 1 || pos.Town == catalog.Destiny3Town && pos.Area == 0
}

func (s *Session) deliveryReady(d catalog.QuestDefinition) ([]catalog.QuestMaterial, error) {
	return s.deliveryMaterials(d, false)
}

func (s *Session) deliveryMaterials(d catalog.QuestDefinition, journal bool) ([]catalog.QuestMaterial, error) {
	if d.Ascension567Active() && !s.atAscension567(d.ID, false) {
		return nil, fmt.Errorf("请在登仙录剧情区域向指定 NPC 交付任务物品。")
	}
	materials, npc, e := catalog.QuestDelivery(d)
	if e != nil {
		return nil, e
	}
	if npc != 0 && !s.HasNPC(npc) && !journal {
		return nil, fmt.Errorf("delivery NPC %d not in current source area", npc)
	}
	items, e := s.Store.Items(context.Background(), s.Role.ID)
	if e != nil {
		return nil, e
	}
	totals := map[uint32]uint64{}
	for _, i := range items {
		if i.Space == 0 && i.Quantity > 0 {
			totals[i.Template] += uint64(i.Quantity)
		}
	}
	for _, m := range materials {
		if totals[m.Template] < uint64(m.Amount) {
			return nil, fmt.Errorf("delivery item %d insufficient", m.Template)
		}
	}
	return materials, nil
}
