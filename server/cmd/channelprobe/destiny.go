package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// The script cache contains the dungeon but lacks event town 135. Recognize
// a single local command in ordinary C17 chat. The selected character comes
// from the connection, never from the speaker fields in the request.
func destinyShortcut(b []byte) bool {
	if len(b) < 16 || len(b) > 32 || len(b)%16 != 0 || (b[0] != 0 && b[0] != 3) {
		return false
	}
	size := binary.LittleEndian.Uint32(b[7:])
	return (size == 5 || size == 6 && len(b) == 32 && b[16] == 0) &&
		string(b[11:16]) == "#4171" && len(bytes.Trim(b[16:], "\x00")) == 0
}

func loadDestiny(a *pvf.Archive, items *sql.DB) (catalog.Dungeon, error) {
	if items == nil || a == nil {
		return catalog.Dungeon{}, fmt.Errorf("destiny requires both scripts and rewards")
	}
	var count int
	err := items.QueryRow(`SELECT count(*) FROM item WHERE kind='stackable' AND
		(id BETWEEN 490023189 AND 490023212 OR id BETWEEN 490023499 AND 490023503 OR id IN (490023497,490023517))`).Scan(&count)
	if err != nil {
		return catalog.Dungeon{}, err
	}
	if count != 31 {
		return catalog.Dungeon{}, fmt.Errorf("incomplete destiny rewards (%d/31)", count)
	}
	return catalog.ImportDestinyDungeon(a)
}

func destinyEligible(d catalog.Dungeon, r characters.Role) bool {
	return d.ID == catalog.DestinyDungeonID && r.ID > 0 && r.ID < 65535 &&
		uint32(r.Level) >= d.MinimumLevel && r.Mode != characters.CharacterModeOdyssey
}

// Keep a run on the connection that owns the loaded scene. A stage is
// committed at its boss, never by the result dialog or an ordinary kill.
type destinyRun struct {
	scene                                     *tutorial.Session
	stage, points, earned, sinCost, relicBoss int
	seen                                      [5]uint16
	chests                                    [5]uint32
	finished                                  bool
}

func enterDestiny(store *characters.Store, d catalog.Dungeon, role characters.Role, town *world.Session) (*destinyRun, []gamewire.RaidPacket, error) {
	if !destinyEligible(d, role) || town == nil || town.Transient || town.Role.ID != role.ID || town.Position.Town == 0 {
		return nil, nil, fmt.Errorf("destiny requires a level 100+ character in town")
	}
	p, err := store.DestinyStatus(context.Background(), role.ID)
	if err != nil {
		return nil, nil, err
	}
	scene, packets, err := startDestinyScene(store, d, role, town.Position)
	if err != nil {
		return nil, nil, err
	}
	run := &destinyRun{scene: scene, sinCost: p.SinCost(), relicBoss: -1}
	if run.sinCost == 77000 {
		run.relicBoss = rand.IntN(5)
	}
	return run, packets, nil
}

// Both events load their initial phase-shift room through the same town
// transition. Event versions own their own profiles, progression and loot.
func startDestinyScene(store *characters.Store, d catalog.Dungeon, role characters.Role, pos characters.Position) (*tutorial.Session, []gamewire.RaidPacket, error) {
	scene, err := tutorial.NewQuestDungeon(d, uint16(role.ID))
	if err != nil {
		return nil, nil, err
	}
	scene.Store, scene.Role = store, role.ID
	scene.FatigueUsed, scene.FatigueLimit = role.FatigueUsed, role.Fatigue
	room, err := scene.Start()
	if err != nil {
		return nil, nil, err
	}
	packets := []gamewire.RaidPacket{
		{ID: 23, Body: gamewire.UserArea(scene.Actor, pos.Town, 255, pos.X, pos.Y)},
		{ID: 26, Body: []byte{0}},
		{ID: 27, Body: make([]byte, 45)},
		{ID: 3, Body: append(binary.LittleEndian.AppendUint16([]byte{1}, scene.Actor), 1)},
		{Kind: 1, ID: 16, Body: []byte{1}},
	}
	for _, v := range room {
		packets = append(packets, gamewire.RaidPacket{Kind: v.Kind, ID: v.ID, Body: v.Body})
	}
	return scene, packets, nil
}

// Grid 1, preset 0. Only the eight-byte C1945 layout observed in CN 115
// identifies both indices. Don't guess indices from arbitrary result bytes.
var destinyNodeKinds = [...]byte{1, 2, 2, 2, 2, 2, 5, 2, 5, 2, 2, 2, 6, 4, 3}

func (r *destinyRun) node(b []byte, now time.Time) error {
	if r == nil || !r.scene.Active || !r.scene.Loaded || r.scene.PlayerDead() || r.finished || len(b) != 8 {
		return fmt.Errorf("destiny node outside active run or malformed")
	}
	stage, node := int(b[1]), int(b[2])
	if stage >= len(r.seen) || node >= len(destinyNodeKinds) {
		return fmt.Errorf("invalid destiny node %d/%d", stage, node)
	}
	bit := uint16(1) << node
	if r.seen[stage]&bit != 0 {
		return nil
	}
	if stage != r.stage {
		return fmt.Errorf("unexpected destiny stage %d, want %d", stage, r.stage)
	}
	switch destinyNodeKinds[node] {
	case 2:
		r.points += 100 + stage*10
	case 4:
		r.points += 120 + stage*30
	case 5:
		r.points += 50 + stage*5
	case 6:
		r.points += 80 + stage*10
	case 3:
		// A boss alone cannot attest to a run. At least one preceding
		// scored node must have been reported for this stage.
		if r.points == 0 {
			return fmt.Errorf("destiny boss without preceding nodes")
		}
		_, earned, chest, err := r.scene.Store.DestinyClear(context.Background(), r.scene.Role,
			stage, r.points+200+stage*100, r.sinCost, r.relicBoss == stage, now)
		if err != nil {
			return err
		}
		r.chests[stage] = chest
		r.earned += earned
		r.stage++
		r.points = 0
	}
	r.seen[stage] |= bit
	return nil
}

func (r *destinyRun) owns(s *tutorial.Session, role int64) bool {
	return r != nil && s != nil && s == r.scene && s.Role == role && s.Active && s.Dungeon.ID == catalog.DestinyDungeonID
}

func (r *destinyRun) handle(op uint16, b []byte) ([]gamewire.RaidPacket, error) {
	if !r.scene.Loaded {
		return nil, fmt.Errorf("destiny scene is not loaded")
	}
	switch op {
	case 1945:
		return nil, r.node(b, time.Now())
	case 1895:
		r.finished = true
		return []gamewire.RaidPacket{{ID: 2047, Body: gamewire.DestinyResult(r.stage, r.earned, r.chests)}}, nil
	case 1897:
		// Card choices are applied by the client within this run.
		return nil, nil
	case 39:
		return retireDestinyMonster(b)
	case 44:
		return []gamewire.RaidPacket{{Kind: 1, ID: 44, Body: characters.Refusal()}}, nil
	}
	return nil, fmt.Errorf("unknown destiny command %d", op)
}

// Phase actors cannot pay ordinary XP, loot or a boss card.
func retireDestinyMonster(b []byte) ([]gamewire.RaidPacket, error) {
	if len(b) < 64 || len(b) > 4096 {
		return nil, fmt.Errorf("invalid destiny monster record")
	}
	retired := append([]byte(nil), b[:2]...)
	retired = append(retired, 0, 0, 0, 0, 255, 0, 0)
	return []gamewire.RaidPacket{{Kind: 1, ID: 39, Body: []byte{1}}, {ID: 38, Body: retired}}, nil
}

func destinySettings(store *characters.Store, role int64, op uint16, b []byte, ready bool) ([]gamewire.RaidPacket, error) {
	ctx := context.Background()
	u32 := binary.LittleEndian.Uint32
	var p characters.DestinyProfile
	var err error
	switch {
	case ready && op == 681 && len(b) >= 16 && len(b) <= 64 && len(b)%16 == 0 && u32(b) == gamewire.DestinyEvent:
		p, err = store.DestinyAction(ctx, role, u32(b[4:]), u32(b[8:]))
	case ready && op == 1896 && len(b) >= 8 && len(b) <= 64:
		p, err = store.DestinyEquip(ctx, role, u32(b), u32(b[4:]))
	default:
		err = fmt.Errorf("invalid destiny settings request or actor outside town")
	}
	var out []gamewire.RaidPacket
	if err != nil {
		actual, readErr := store.DestinyStatus(ctx, role)
		if readErr == nil {
			out = append(out, gamewire.RaidPacket{ID: 2047, Body: gamewire.DestinyStatus(actual)})
		}
	} else {
		out = append(out, gamewire.RaidPacket{ID: 2047, Body: gamewire.DestinyStatus(p)})
	}
	if op == 681 {
		out = append(out, gamewire.RaidPacket{Kind: 1, ID: 681, Body: gamewire.DestinyReply(b, err == nil)})
	}
	return out, err
}
