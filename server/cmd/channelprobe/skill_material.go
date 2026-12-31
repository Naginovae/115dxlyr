package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
)

// Commands are serial on one game connection. Bind replays to the same
// character and body, including across room transitions on this connection.
type skillMaterialUse struct {
	role        int64
	sequence    uint16
	body, reply []byte
	err         error
}

func (u *skillMaterialUse) apply(scene *tutorial.Session, role int64, seq uint16, r characters.DiscardRequest) ([]byte, bool, error) {
	if u.role == role && u.reply != nil && seq == u.sequence {
		if bytes.Equal(r.Body, u.body) {
			return u.reply, true, u.err
		}
		return gamewire.SkillMaterialReply(r.Space, r.Slot, r.Count, false), true, entryDenied("技能消耗请求不一致。")
	}
	if u.role == role && u.reply != nil && int16(seq-u.sequence) < 0 {
		return gamewire.SkillMaterialReply(r.Space, r.Slot, r.Count, false), true, entryDenied("技能消耗请求已失效。")
	}
	var err error
	switch {
	case r.Reason != 2 || r.Space != 0 || r.Template != 3037 || r.Slot < 3 || r.Count == 0:
		err = entryDenied("技能材料或背包位置无效。")
	case scene == nil || !scene.Active || !scene.Loaded || scene.PlayerDead() || scene.Completed || scene.RaidRoomCleared || scene.ResultPackets != nil || scene.Role != role || int64(scene.Actor) != role || scene.Store == nil || !scene.Normal || scene.Odyssey:
		err = entryDenied("当前无法消耗技能材料。")
	case scene.Dungeon.ID == catalog.DestinyDungeonID || scene.Dungeon.ID == catalog.Destiny3DungeonID:
		// Event 4171 has [free skill consume item] and no ordinary item debit.
	default:
		_, err = scene.Store.ConsumeStackableCount(context.Background(), role, r.Slot, r.Template, r.Count)
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, characters.ErrInsufficientStack) {
			err = entryDenied("无色小晶块不足或格位已变动，请检查背包。")
		}
	}
	reply := gamewire.SkillMaterialReply(r.Space, r.Slot, r.Count, err == nil)
	*u = skillMaterialUse{role: role, sequence: seq, body: r.Body, reply: reply, err: err}
	return reply, false, err
}
