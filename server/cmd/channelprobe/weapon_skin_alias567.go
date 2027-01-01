package main

import (
	"crypto/sha256"
	"dnflocal/internal/catalog"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

const weaponAliasInputPVF567 = "8117a35655daa55052b0640f0af88c4672242e4b3f430ded148670e45135557d"

type weaponSkinAliasManifest567 struct {
	Version       int               `json:"version"`
	SourcePVF     string            `json:"source_pvf_sha256"`
	CatalogSource string            `json:"catalog_source_sha256"`
	ClientPVF     string            `json:"client_pvf_sha256"`
	Aliases       map[uint32]uint32 `json:"aliases"`
}

func weaponAliasHashValid567(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32
}

// The generated appearance-only aliases exist in the exact patched client PVF,
// not in the server's original catalog. Verify both fingerprints before
// enabling a single alias. Never import these IDs into inventory/catalog data.
func loadWeaponSkinAliases567(manifestPath, clientPVF, catalogSource, manifestHash string) (map[uint32]uint32, error) {
	if manifestPath == "" && clientPVF == "" && manifestHash == "" {
		return nil, nil
	}
	if manifestPath == "" || clientPVF == "" || !weaponAliasHashValid567(manifestHash) {
		return nil, fmt.Errorf("weapon alias manifest, expected manifest hash, and actual client PVF are required")
	}
	raw, e := os.ReadFile(manifestPath)
	if e != nil {
		return nil, e
	}
	if len(raw) > 16<<20 {
		return nil, fmt.Errorf("weapon alias manifest too large")
	}
	digest := sha256.Sum256(raw)
	if !strings.EqualFold(manifestHash, hex.EncodeToString(digest[:])) {
		return nil, fmt.Errorf("weapon alias manifest hash mismatch")
	}

	var m weaponSkinAliasManifest567
	if e = json.Unmarshal(raw, &m); e != nil {
		return nil, e
	}
	if m.Version != 1 || !strings.EqualFold(m.SourcePVF, weaponAliasInputPVF567) || !weaponAliasHashValid567(m.CatalogSource) || !strings.EqualFold(m.CatalogSource, catalogSource) || !weaponAliasHashValid567(m.ClientPVF) || strings.EqualFold(m.ClientPVF, m.SourcePVF) || len(m.Aliases) == 0 || len(m.Aliases) > 100000 {
		return nil, fmt.Errorf("weapon alias manifest source/client/version mismatch")
	}
	for skin, alias := range m.Aliases {
		if skin == 0 || skin == ^uint32(0) || alias < 690100000 || alias >= 690200000 || skin == alias || m.Aliases[alias] != 0 {
			return nil, fmt.Errorf("invalid weapon alias %d -> %d", skin, alias)
		}
	}
	f, e := os.Open(clientPVF)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	hasher := sha256.New()
	if _, e = io.Copy(hasher, f); e != nil {
		return nil, e
	}
	if !strings.EqualFold(m.ClientPVF, hex.EncodeToString(hasher.Sum(nil))) {
		return nil, fmt.Errorf("weapon alias client PVF hash mismatch")
	}
	return m.Aliases, nil
}

func verifiedWeaponSkinAlias567(aliases map[uint32]uint32, skin uint32, gear *catalog.PVFEquipmentLookup) uint32 {
	id := aliases[skin]
	if id == 0 || gear == nil {
		return 0
	}
	source, ok := gear.Item(skin)
	if !ok || source.Kind != "[weapon]" || source.Stackable {
		return 0
	}
	// An existing independently sourced, non-weapon-avatar ID cannot be
	// treated as a generated alias. Current original catalog has no aliases.
	if _, ok := gear.Item(id); ok {
		return 0
	}
	return id
}
