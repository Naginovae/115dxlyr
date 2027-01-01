package catalog

// Native 56.7 product is a permanent character-specific weapon appearance.
// The live C507 action code 199 is the current reader for this script; old
// 169/198 remain accepted only at a genuine owned skin product endpoint.
func NativeWeaponSkinRegistration567(s Script) bool {
	return shopTag(s, "[stackable type]", "[waste]", 0) && shopTag(s, "[action type]", "[add skin storage]", 40000) && shopTag(s, "[action target]", "[character]") && shopTag(s, "[action expiration info]", "[unlimit]")
}
