package main

import "dnflocal/internal/catalog"

// Registration eligibility needs authored PVF job, level and part tags.
// Generic commerce lookups intentionally omit those tags; a mall entry must
// not hide an existing, legal avatar from a saved buff configuration.
func buffSourceLookup567(pvf, fallback func(uint32) (catalog.Item, bool)) func(uint32) (catalog.Item, bool) {
	return func(id uint32) (catalog.Item, bool) {
		if pvf != nil {
			if item, ok := pvf(id); ok {
				return item, true
			}
		}
		if fallback != nil {
			return fallback(id)
		}
		return catalog.Item{}, false
	}
}

func buffItemLookup567(gear *catalog.PVFEquipmentLookup, fallback func(uint32) (catalog.Item, bool)) func(uint32) (catalog.Item, bool) {
	if gear == nil {
		return buffSourceLookup567(nil, fallback)
	}
	return buffSourceLookup567(gear.Item, fallback)
}
