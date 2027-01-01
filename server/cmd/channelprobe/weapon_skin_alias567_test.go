package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWeaponSkinAliases567RealManifest(t *testing.T) {
	dir := os.Getenv("DNF_STAGE34_ALIAS_RESOURCE")
	if dir == "" {
		t.Skip("no stage34 generated alias resource")
	}
	manifest := filepath.Join(dir, "weapon-skin-alias-manifest567.json")
	pvf := filepath.Join(dir, "Script.weapon-alias567.pvf")
	const catalogHash = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"
	const hash = "339b170f00f8a1c15e855d53022005aff607bc6626cf74abfc59bfb16a0ced8d"
	aliases, e := loadWeaponSkinAliases567(manifest, pvf, catalogHash, hash)
	if e != nil {
		t.Fatal(e)
	}
	if len(aliases) != 34015 || aliases[101040575] != 690100002 || aliases[101040561] != 690100001 || aliases[101010975] != 690100000 {
		t.Fatal("unexpected generated alias map")
	}
	if _, e = loadWeaponSkinAliases567(manifest, pvf, catalogHash, catalogHash); e == nil {
		t.Fatal("wrong manifest hash accepted")
	}
	if _, e = loadWeaponSkinAliases567(manifest, pvf, hash, hash); e == nil {
		t.Fatal("wrong source catalog hash accepted")
	}
	if _, e = loadWeaponSkinAliases567(manifest, manifest, catalogHash, hash); e == nil {
		t.Fatal("wrong active PVF accepted")
	}
}
