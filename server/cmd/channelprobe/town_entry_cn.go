package main

import (
	"dnflocal/internal/quest"
	"fmt"
)

// The CN client checks equipment, quests and skill guides when it processes
// world initialization. Restore those facts first, then place the character.
// The tutorial, diagnostic prefixes and the older client keep their own order.
func townEntryCN(plan []entryPacket, guide []byte, quests []quest.Packet) ([]entryPacket, error) {
	out := make([]entryPacket, 0, len(plan)+1+len(quests))
	late := map[string]entryPacket{}
	for _, p := range plan {
		switch p.Name {
		case "initial_skills", "actor_detail", "world_initialization_complete", "actor_placement", "area_actor_binding":
			if _, ok := late[p.Name]; ok {
				return nil, fmt.Errorf("duplicate town packet %s", p.Name)
			}
			late[p.Name] = p
		default:
			out = append(out, p)
		}
	}
	if len(late) != 5 || len(guide) == 0 {
		return nil, fmt.Errorf("incomplete CN town entry")
	}
	out = append(out, late["initial_skills"], entryPacket{"skill_guide_snapshot", 0, 1485, guide}, late["actor_detail"])
	for _, p := range quests {
		out = append(out, entryPacket(p))
	}
	return append(out, late["world_initialization_complete"], late["actor_placement"], late["area_actor_binding"]), nil
}
