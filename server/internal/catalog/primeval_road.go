package catalog

// PrimevalRoad belongs to the event export. The character's quest keys
// still use the server's primary catalog so existing saves stay readable.
type PrimevalRoad struct {
	Dungeon PrimevalRoadDungeon
	Loot    *PrimevalRoadLoot
}
