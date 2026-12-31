package catalog

import (
	"errors"
	"os"
	"testing"
)

func TestCurrentPVFDisjointProjectionForCapturedRing(t *testing.T) {
	const hash = "1efd0c5a1d8250656f66a874069387218766104cad515efaf1751bf3ebdc9e07"
	g, e := LoadGameplay("../../../data/catalog/gameplay-disjoint-staged.json", hash)
	if errors.Is(e, os.ErrNotExist) {
		// The packaged DFO catalog also contains this captured ring and
		// disjoint.etc. Pin its own source and keep the same reward assertions.
		const packaged = "a7429f0f9bb7283bbf9a3ae50e9623082d9c38a0f009d248a7d6ee8b87086144"
		g, e = LoadGameplay("../../catalogs/test-dfo/gameplay.json", packaged)
	}
	if e != nil {
		t.Fatal(e)
	}
	reward, e := g.DisjointEquipment(400320513)
	if e != nil {
		t.Fatal(e)
	}
	if reward.Template != 3037 || reward.Count != 3 || g.Items[reward.Template].Source.Path != "stackable/material/cubepiece_clear.stk" {
		t.Fatalf("current PVF reward=%+v definition=%+v", reward, g.Items[reward.Template])
	}
}
