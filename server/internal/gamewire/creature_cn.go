package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"

	"dnflocal/internal/characters"
)

func isCreatureSlot(slot uint16) bool { return slot == 26 || slot == 33 }

func CreatureLevel(i characters.Item) byte {
	if i.Creature == nil {
		return 0
	}
	return i.Creature.Level
}

// CreatureInventory is NOTI13 for the pet bag. Unlike avatar space, it
// takes no expansion parameter and all records are exactly 212 bytes.
func CreatureInventory(items []characters.Item) ([]byte, error) {
	var rows []ItemRecord
	var seen [432]bool
	for _, i := range items {
		if i.Space != characters.CreatureSpace {
			continue
		}
		if int(i.Slot) >= len(seen) || seen[i.Slot] || i.Template == 0 || i.Template == ^uint32(0) {
			return nil, fmt.Errorf("invalid creature inventory slot %d", i.Slot)
		}
		if (i.Slot < 320) != (i.Creature != nil) && !(i.Slot < 320 && i.Creature == nil && characters.PetEgg567(i.Template)) || i.Creature != nil && i.Creature.Key == 0 || i.Slot >= 376 && (i.Template != characters.PetFood567 && i.Template != characters.PetRename567 || len(i.State) != 212 || binary.LittleEndian.Uint32(i.State[6:]) == 0) {
			return nil, fmt.Errorf("creature inventory identity mismatch at slot %d", i.Slot)
		}
		seen[i.Slot] = true
		rows = append(rows, StoredItemRecord(i))
	}
	return ItemList(characters.CreatureSpace, rows, true), nil
}

func creatureName(i characters.Item) ([]byte, error) {
	c := i.Creature
	if c == nil || c.Key == 0 || c.Satiety > 100 || c.Level == 0 || i.Template == 0 || i.Template == ^uint32(0) {
		return nil, fmt.Errorf("invalid creature instance at %d/%d", i.Space, i.Slot)
	}
	if c.Name == "" {
		return nil, nil
	}
	b, err := characters.EncodeName(c.Name)
	if err != nil || len(b) >= 30 || bytes.IndexByte(b, 0) >= 0 {
		return nil, fmt.Errorf("invalid creature name for key %d", c.Key)
	}
	return b, nil
}

// CreatureLists builds NOTI105, a keyed list containing both worn and
// stored pets. The one-byte count may need two packets for a full bag.
func CreatureLists(items []characters.Item) ([][]byte, error) {
	var pets []characters.Item
	for _, i := range items {
		if (i.Space == characters.CreatureSpace && i.Slot < 320) || (i.Space == 3 && isCreatureSlot(i.Slot)) {
			if i.Creature == nil {
				if i.Space == characters.CreatureSpace && characters.PetEgg567(i.Template) {
					continue
				}
				return nil, fmt.Errorf("missing creature instance at %d/%d", i.Space, i.Slot)
			}
			pets = append(pets, i)
		}
	}
	sort.Slice(pets, func(i, j int) bool { return pets[i].Creature.Key < pets[j].Creature.Key })
	var out [][]byte
	var previous uint32
	for start := 0; start < len(pets); start += 255 {
		batch := pets[start:min(start+255, len(pets))]
		b := []byte{byte(len(batch))}
		for _, i := range batch {
			name, err := creatureName(i)
			if err != nil {
				return nil, err
			}
			c := i.Creature
			if c.Key == previous {
				return nil, fmt.Errorf("duplicate creature key %d", c.Key)
			}
			previous = c.Key
			b = binary.LittleEndian.AppendUint32(b, c.Key)
			b = append(b, c.Satiety, 0)
			b = binary.LittleEndian.AppendUint32(b, c.Experience)
			b = append(b, c.Level)
			b = appendLengthPrefixedBlock(b, name)
			b = append(b, 0)
		}
		out = append(out, append(b, make([]byte, (-len(b))&7)...))
	}
	return out, nil
}

// Attributes and name are owned by the pet at slot 26. A cosmetic pet
// at slot 33 only supplies its visual template.
func equippedCreature(items []characters.Item) (attributes, appearance *characters.Item, err error) {
	for n := range items {
		i := &items[n]
		if i.Space != 3 || !isCreatureSlot(i.Slot) {
			continue
		}
		if _, e := creatureName(*i); e != nil {
			return nil, nil, e
		}
		dst := &attributes
		if i.Slot == 33 {
			dst = &appearance
		}
		if *dst != nil {
			return nil, nil, fmt.Errorf("duplicate worn creature slot %d", i.Slot)
		}
		*dst = i
	}
	if appearance == nil {
		appearance = attributes
	}
	return
}

// CreatureGrowth is NOTI102 for the active pet. There is no growth
// notification when a character has only a cosmetic appearance.
func CreatureGrowth(items []characters.Item) ([]byte, error) {
	worn, _, err := equippedCreature(items)
	if err != nil || worn == nil {
		return nil, err
	}
	b := make([]byte, 16)
	b[0] = worn.Creature.Level
	binary.LittleEndian.PutUint32(b[2:], worn.Creature.Experience)
	return b, nil
}

// The mode-0 entity suffix follows the variable equipment list. The
// creature field is u32 template, u32 byte count, GBK name, u8 visible.
// Preserve fields after it, including variable-length guild information.
func appendCreatureAppearance(b, tail []byte, items []characters.Item) ([]byte, error) {
	pet, look, err := equippedCreature(items)
	if err != nil {
		return nil, err
	}
	if pet == nil {
		return append(b, tail...), nil
	}
	if len(tail) < 261 || tail[8] != 0 || binary.LittleEndian.Uint32(tail[35:39]) != 0 {
		return nil, fmt.Errorf("unsupported actor creature suffix")
	}
	name, err := creatureName(*pet)
	if err != nil {
		return nil, err
	}
	b = append(b, tail[:31]...)
	b = binary.LittleEndian.AppendUint32(b, look.Template)
	b = appendLengthPrefixedBlock(b, name)
	b = append(b, 1)
	return append(b, tail[40:]...), nil
}

// SetLegacyCreatureLevel applies to the unpadded 55.9 actor_detail
// builder. The 56.5 builder sets this byte before padding the skill tail.
func SetLegacyCreatureLevel(body []byte, items []characters.Item) error {
	if len(body) < 363+15+149 || body[0] != 1 || binary.LittleEndian.Uint32(body[267:271]) != 91 {
		return fmt.Errorf("expected a legacy actor detail")
	}
	pet, _, err := equippedCreature(items)
	if err != nil {
		return err
	}
	var level byte
	if pet != nil {
		level = pet.Creature.Level
	}
	body[len(body)-21] = level
	return nil
}
