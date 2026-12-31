package gamewire

import (
	"encoding/binary"
	"fmt"
	"time"
)

const michaelaHomeDungeon = 100005122

// A C72 retreat is independent of clearing the room. Other result choices
// must never be interpreted as a request to abandon an ongoing battle.
func IsMichaelaRetreat(body []byte) bool {
	return len(body) == 16 && body[0] == 1 && body[1] == 2 && body[2] <= 1
}

func MichaelaRetreatAck() RaidPacket {
	return RaidPacket{1, 72, OrderNavigation(2)}
}

// DecodeMichaelaLocation reads C2367 in HandleMichaelaField. One form
// carries an int32 after a prefix. A zero word selects the one-byte form.
// During loading, a 16-byte C2367 can also be a confirmation. The session
// must handle that case before asking for a new destination.
func DecodeMichaelaLocation(p []byte) (uint32, error) {
	if len(p) != 8 && len(p) != 16 {
		return 0, fmt.Errorf("invalid Michaela C2367 extent %d", len(p))
	}
	if len(p) == 16 && (p[13] != 0 || p[14] != 0 || p[15] != 0) {
		return 0, fmt.Errorf("invalid Michaela C2367 padding")
	}
	location := binary.LittleEndian.Uint32(p[1:5])
	if location == 0 {
		location = uint32(p[0])
	}
	if location == 0 || location > 0x7fffffff {
		return 0, fmt.Errorf("invalid Michaela location %d", location)
	}
	return location, nil
}

// Cn110MichaelaFieldR32, normal phase 1 preset 11. The resource object
// numbers come from the same nodes used in the initial N2945.
func michaelaNormalTarget(location uint32) (dungeon, object uint32) {
	for _, node := range michaelaNormalNodes() {
		if node.location != location {
			continue
		}
		switch node.object {
		case 161, 162, 163, 164:
			return 100005126 + (node.object - 161), node.object
		case 151, 152, 153, 154:
			return 100005130 + (node.object - 151), node.object
		case 171, 172, 173:
			return 100005134 + (node.object - 171), node.object
		}
	}
	return 0, 0
}

func (r RaidRoster) michaelaOpening(location uint32) (uint32, uint32) {
	switch r.Request.Difficulty() {
	case "hard":
		for _, n := range michaelaHardNodes() {
			if n.location != location {
				continue
			}
			switch n.object {
			case 251:
				return 100005144, n.object
			case 261, 262:
				return 100005142 + n.object - 261, n.object
			default:
				return 100005137 + n.object - 271, n.object
			}
		}
	case "match":
		if location >= 101 && location <= 103 {
			return 100005126 + location - 101, location
		}
	case "normal":
		return michaelaNormalTarget(location)
	}
	return 0, 0
}

func (r RaidRoster) MichaelaTarget(location uint32, now time.Time) (uint32, bool) {
	if r.Request.Difficulty() == "single" {
		return MichaelaTarget(location, true, now)
	}
	d, _ := r.michaelaOpening(location)
	return d, d != 0
}

// MichaelaTarget resolves combat entries only. Pass the opening snapshot's
// time so crossing a weekly reset cannot change an active single route.
func MichaelaTarget(location uint32, single bool, now time.Time) (uint32, bool) {
	if single {
		dungeon, node := michaelaSingleRoute(now)
		if location < node.location-4 || location > node.location {
			return 0, false
		}
		return dungeon, true
	}
	dungeon, _ := michaelaNormalTarget(location)
	return dungeon, dungeon != 0
}

// MichaelaTravelPackets constructs C2367 and the scene and participant
// changes for a single actor. In both directions location identifies the
// combat node. The session must check the current route with MichaelaTarget.
func MichaelaTravelPackets(actor uint16, from, to, location uint32, scene []RaidPacket) ([]RaidPacket, error) {
	return michaelaTravelPackets(actor, from, to, location, scene, nil, 0, false)
}

// MichaelaTravelPackets also projects the member's squad, battle location
// and elapsed raid time. The caller retains the combat location for return.
func (r RaidRoster) MichaelaTravelPackets(from, to, location uint32, scene []RaidPacket, elapsed time.Duration) ([]RaidPacket, error) {
	return michaelaTravelPackets(r.Actor, from, to, location, scene, &r, elapsed, false)
}

// At camp the participant is already on the home node but is not inside
// the staging dungeon. No participant should be removed from that dungeon.
func (r RaidRoster) MichaelaFromCamp(to, location uint32, scene []RaidPacket, elapsed time.Duration) ([]RaidPacket, error) {
	if to != michaelaHomeDungeon {
		return michaelaTravelPackets(r.Actor, michaelaHomeDungeon, to, location, scene, &r, elapsed, true)
	}
	if location != 1 || r.State != 2 {
		return nil, fmt.Errorf("invalid Michaela staging return")
	}
	packets := append([]RaidPacket{{1, 2367, []byte{1}}}, scene...)
	packets = append(packets, RaidPacket{0, 571, MichaelaEntered(to, r.Actor)}, michaelaMove(r.Actor, r.michaelaCampLocation(), 1))
	return r.withMichaelaStatus(packets, 1, true, elapsed)
}

func (r RaidRoster) michaelaCampLocation() uint32 {
	if r.Request.Options[4] == 2 {
		return 0
	}
	return 1
}

// S72 goes to the waiting town. N571 operations 3 and 0 release the
// occupied node before town placement. Neither operation clears the boss.
func (r RaidRoster) MichaelaRetreat(from, node uint32, alive []byte, town []RaidPacket, elapsed time.Duration) ([]RaidPacket, error) {
	if r.State != 2 || node == 0 || from == 0 || from == michaelaHomeDungeon {
		return nil, fmt.Errorf("invalid Michaela retreat")
	}
	packets := []RaidPacket{MichaelaRetreatAck()}
	if len(alive) > 0 {
		if len(alive) != 8 || binary.LittleEndian.Uint16(alive) != r.Actor || alive[2] != 1 {
			return nil, fmt.Errorf("unexpected retreat actor")
		}
		packets = append(packets, RaidPacket{0, 32, alive})
	}
	for _, op := range []byte{3, 0} {
		body := MichaelaEntered(from, r.Actor)
		body[5] = op
		packets = append(packets, RaidPacket{0, 571, body})
	}
	packets = append(packets, town...)
	next := r.michaelaCampLocation()
	packets = append(packets, michaelaMove(r.Actor, node, next))
	return r.withMichaelaStatus(packets, next, true, elapsed)
}

func michaelaMove(actor uint16, prev, next uint32) RaidPacket {
	member := make([]byte, 17)
	binary.LittleEndian.PutUint32(member, uint32(actor))
	binary.LittleEndian.PutUint32(member[4:], prev)
	binary.LittleEndian.PutUint32(member[8:], next)
	binary.LittleEndian.PutUint32(member[13:], 200000)
	return RaidPacket{0, 2781, member}
}

func michaelaTravelPackets(actor uint16, from, to, location uint32, scene []RaidPacket, roster *RaidRoster, elapsed time.Duration, fromCamp bool) ([]RaidPacket, error) {
	if actor == 0 || actor == 0xffff || (from == michaelaHomeDungeon) == (to == michaelaHomeDungeon) {
		return nil, fmt.Errorf("invalid Michaela actor or travel endpoints")
	}
	returning := to == michaelaHomeDungeon
	combat := to
	if returning {
		combat = from
	}
	homeLocation := uint32(1)
	dungeon, object := michaelaNormalTarget(location)
	if roster != nil {
		dungeon, object = roster.michaelaOpening(location)
	}
	single := combat >= 100005226 && combat <= 100005229
	if single {
		// The run may end in a different week. Use the already selected
		// dungeon to validate the route and identify its object on return.
		week := combat - 100005226
		save := 100 + 10*week
		if location < save || location > save+4 {
			return nil, fmt.Errorf("location %d outside Michaela single route %d", location, combat)
		}
		homeLocation = 0
		object = [...]uint32{262, 261, 363, 351}[week]
	} else if dungeon == 0 || combat != dungeon {
		return nil, fmt.Errorf("invalid Michaela phase one destination %d at %d", combat, location)
	}
	if roster != nil {
		mode := roster.Request.Difficulty()
		if roster.State != 2 || mode == "" || single != (mode == "single") {
			return nil, fmt.Errorf("Michaela travel does not match active raid")
		}
	}
	prev, next := homeLocation, location
	if returning {
		prev, next = next, prev
	}
	return michaelaTransfer(actor, from, to, prev, next, object, scene, roster, elapsed, fromCamp)
}

func validateMichaelaScene(actor uint16, to uint32, scene []RaidPacket) error {
	ids := [...]uint16{23, 26, 27, 3, 28, 29, 3}
	if len(scene) != len(ids) {
		return fmt.Errorf("incomplete Michaela destination scene")
	}
	for i, id := range ids {
		if scene[i].Kind != 0 || scene[i].ID != id {
			return fmt.Errorf("expected Michaela scene N%d at index %d", id, i)
		}
		body := scene[i].Body
		switch id {
		case 23:
			if len(body) < 2 || binary.LittleEndian.Uint16(body) != actor {
				return fmt.Errorf("Michaela gate actor mismatch")
			}
		case 3:
			if len(body) < 4 || binary.LittleEndian.Uint16(body[1:]) != actor || body[3] != 1 {
				return fmt.Errorf("Michaela scene actor mismatch")
			}
		case 28:
			if len(body) < 4 || binary.LittleEndian.Uint32(body) != to {
				return fmt.Errorf("Michaela scene does not match dungeon %d", to)
			}
		}
	}
	return nil
}

// Both the scripted and the randomized board have already resolved their
// endpoints here. Only the scene installation and participant order are shared.
func michaelaTransfer(actor uint16, from, to, prev, next, object uint32, scene []RaidPacket, roster *RaidRoster, elapsed time.Duration, fromCamp bool) ([]RaidPacket, error) {
	if err := validateMichaelaScene(actor, to, scene); err != nil {
		return nil, err
	}
	returning := to == michaelaHomeDungeon
	elapsed = max(0, elapsed)
	party := byte(1)
	if roster != nil {
		if roster.Party == 0 {
			roster.Party = 1
		}
		party = roster.Party
	}
	move := michaelaMove(actor, prev, next)
	leave := RaidPacket{0, 571, MichaelaEntered(from, actor)}
	leave.Body[5] = 0
	enter := RaidPacket{0, 571, MichaelaEntered(to, actor)}

	// The two C2367 branches order the N571 pair differently relative to
	// room installation. Home only gets its member location after both.
	packets := []RaidPacket{{1, 2367, []byte{1}}}
	if returning {
		packets = append(packets, scene...)
		packets = append(packets, leave, enter, move)
	} else {
		packets = append(packets, move)
		if !fromCamp {
			packets = append(packets, leave)
		}
		packets = append(packets, scene...)
		engaged := michaelaRows(1, 20)
		binary.LittleEndian.PutUint32(engaged[4:], uint32(elapsed/time.Second))
		binary.LittleEndian.PutUint32(engaged[12:], object)
		binary.LittleEndian.PutUint32(engaged[16:], 0xffffffff)
		binary.LittleEndian.PutUint32(engaged[20:], uint32(party))
		packets = append(packets, enter, RaidPacket{0, 2785, engaged})
	}
	if roster != nil {
		return roster.withMichaelaStatus(packets, next, returning, elapsed)
	}
	return packets, nil
}

func (roster RaidRoster) withMichaelaStatus(packets []RaidPacket, next uint32, returning bool, elapsed time.Duration) ([]RaidPacket, error) {
	rec, err := roster.Record()
	if err != nil {
		return nil, err
	}
	members, err := roster.Members()
	if err != nil {
		return nil, err
	}
	// RaidRoster.member ends with location and a reserved int32.
	// N578/3 additionally ends with the filter and auxiliary count.
	binary.LittleEndian.PutUint32(rec[len(rec)-8:], next)
	binary.LittleEndian.PutUint32(members[len(members)-13:], next)
	packets = append(packets, RaidPacket{0, 578, rec}, RaidPacket{0, 578, members})
	if mode := roster.Request.Difficulty(); returning && (mode == "normal" || mode == "hard") {
		period := int64(690000)
		if mode == "hard" {
			period = 330000
		}
		// BroadcastMichaelaSanctuaryTickR2Async at normal home.
		tick := []byte{2}
		for _, v := range []uint32{981, uint32(elapsed.Milliseconds() % period), 995, 0} {
			tick = binary.LittleEndian.AppendUint32(tick, v)
		}
		packets = append(packets, RaidPacket{0, 570, tick})
	}
	return packets, nil
}
