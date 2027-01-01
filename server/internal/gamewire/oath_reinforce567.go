package gamewire

import (
	"dnflocal/internal/characters"
	"fmt"
)

// Exact old native 2417/2418 request lengths. The caller must opt in on 567
// until it has captured a live request with the same contract.
func DecodeOathUpgrade567(body []byte) (tier, group byte, e error) {
	if len(body) != 16 || body[0] < 1 || body[0] > 9 || body[1] < 1 || body[1] > 2 {
		return 0, 0, fmt.Errorf("invalid C2417")
	}
	for _, v := range body[2:] {
		if v != 0 {
			return 0, 0, fmt.Errorf("invalid C2417 padding")
		}
	}
	return body[0], body[1], nil
}
func DecodeOathOption567(body []byte) (tier, option byte, e error) {
	if len(body) != 4 || body[0] < 1 || body[0] > 9 || body[1] > 2 || body[2] != 0 || body[3] != 0 {
		return 0, 0, fmt.Errorf("invalid C2418")
	}
	return body[0], body[1], nil
}
func OathUpgradeResult567(op uint16, success bool, tier, option byte) RaidPacket {
	b := make([]byte, 16)
	if success {
		b[0] = 1
		b[1] = tier
		if op == 2418 {
			b[2] = option
		}
	} else {
		b[1] = 1
	}
	return RaidPacket{Kind: 1, ID: op, Body: b}
}
func OathReinforceSnapshot567(choice uint32, state characters.OathReinforceState567) RaidPacket {
	p := OathSelectionSnapshot(choice)
	if choice != 0 && state.Level <= 9 {
		copy(p.Body[4:15], state.Wire())
	}
	return p
}
func SetActorDetailOathReinforce567(body []byte, choice uint32, state characters.OathReinforceState567) error {
	if !IsEntry565ActorDetail(body) {
		return fmt.Errorf("oath actor detail extent mismatch")
	}
	copy(body[5+237:5+252], OathReinforceSnapshot567(choice, state).Body[:15])
	return nil
}
