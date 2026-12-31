package main

import (
	"context"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// CN 56.5 command editor (RVA 0x37DA570) sends one complete list for the
// character. It can include skills not yet learned on the active page.
// The client applies the pending list on S331 (0x50A7500) and restores
// saved bindings from N19 on entry and subsequent skill refreshes.
func saveSkillCommandsCN(store *characters.Store, role characters.Role, starter catalog.Starter, op uint16, body []byte) (int, error) {
	var commands map[uint16][]byte
	switch op {
	case 331:
		var err error
		commands, err = gamewire.DecodeSkillCommandsCN(body)
		if err != nil {
			return 0, err
		}
		profession, err := starter.Profession(role.Profession)
		if err != nil {
			return 0, err
		}
		for id, keys := range commands {
			if _, ok := profession.SkillDefinitions[id]; !ok {
				return 0, fmt.Errorf("unknown skill %d for profession %d", id, role.Profession)
			}
			if !validSkillCommandCN(keys) {
				return 0, fmt.Errorf("invalid command for skill %d", id)
			}
		}
	case 332:
		// The reset button (0x6EA0830) sends no parameters.
		if len(body) != 0 {
			return 0, fmt.Errorf("unexpected C332 payload")
		}
	default:
		return 0, fmt.Errorf("unknown skill command request %d", op)
	}
	if err := store.ReplaceSkillCommands(context.Background(), role.ID, commands); err != nil {
		return 0, err
	}
	return len(commands), nil
}

// Match the CN N19 command reader (0x37DB8A0). A single Space (8) or Z (4)
// is legal. X and C require a direction. Held directions use codes 9..12.
func validSkillCommandCN(keys []byte) bool {
	if len(keys) == 0 {
		return true // explicit removal
	}
	if len(keys) > 5 {
		return false
	}
	for _, k := range keys[:len(keys)-1] {
		if k > 3 && (k < 9 || k > 12) {
			return false
		}
	}
	switch keys[len(keys)-1] {
	case 4, 8:
		return true
	case 5, 6:
		return len(keys) > 1
	}
	return false
}
