package catalog

import "fmt"

// Exact 56.7.15 recipe scripts under stackable/professional/recipe. Only
// uncomplicated craftmanship items with a profession skill are represented;
// the four impossible-content recipes stay unsupported until their contextual
// restrictions are verified. No localized names or inferred prices.
type ExpertMaterial567 struct{ Item, Count uint32 }
type ExpertCraftRule567 struct {
	Kind          byte
	Required      uint32
	Input, Output []ExpertMaterial567
}

var expertCraftRules567 = map[uint32]ExpertCraftRule567{
	2600507:  {1, 5, []ExpertMaterial567{{3167, 100}, {3262, 600}, {3227, 50}}, []ExpertMaterial567{{22237, 1}}},
	2600508:  {1, 9, []ExpertMaterial567{{3167, 200}, {3262, 800}, {3227, 50}}, []ExpertMaterial567{{440355, 1}}},
	2600512:  {1, 1, []ExpertMaterial567{{3167, 10}, {3037, 300}}, []ExpertMaterial567{{2600482, 1}}},
	2600513:  {1, 3, []ExpertMaterial567{{2600482, 1}, {3037, 400}, {3034, 200}}, []ExpertMaterial567{{2600483, 1}}},
	2600514:  {1, 5, []ExpertMaterial567{{2600483, 1}, {3037, 500}, {3033, 200}}, []ExpertMaterial567{{2600484, 1}}},
	2600515:  {1, 7, []ExpertMaterial567{{2600484, 1}, {3037, 600}, {3036, 200}}, []ExpertMaterial567{{2600485, 1}}},
	2600516:  {1, 9, []ExpertMaterial567{{2600485, 1}, {3037, 700}, {3035, 200}}, []ExpertMaterial567{{2600486, 1}}},
	2600653:  {1, 11, []ExpertMaterial567{{2600486, 1}, {3037, 800}, {3036, 200}}, []ExpertMaterial567{{2600550, 1}}},
	2600141:  {1, 1, []ExpertMaterial567{{3033, 10}, {2610030, 1}}, []ExpertMaterial567{{2610034, 1}}},
	2600142:  {1, 1, []ExpertMaterial567{{3034, 10}, {2610030, 1}}, []ExpertMaterial567{{2610035, 1}}},
	2600143:  {1, 1, []ExpertMaterial567{{3035, 10}, {2610030, 1}}, []ExpertMaterial567{{2610036, 1}}},
	2600144:  {1, 1, []ExpertMaterial567{{3036, 10}, {2610030, 1}}, []ExpertMaterial567{{2610037, 1}}},
	2600145:  {1, 1, []ExpertMaterial567{{3037, 10}, {2610030, 1}}, []ExpertMaterial567{{2610038, 1}}},
	10015514: {4, 1, []ExpertMaterial567{{2610048, 3}, {2610030, 1}}, []ExpertMaterial567{{10015515, 1}}},
	10015519: {4, 11, []ExpertMaterial567{{2610048, 12}, {2610047, 1}, {2610038, 7}}, []ExpertMaterial567{{10015524, 1}}},
	10015525: {4, 11, []ExpertMaterial567{{2610048, 12}, {2610047, 1}, {2610038, 7}}, []ExpertMaterial567{{10015518, 1}}},
	2600083:  {4, 1, []ExpertMaterial567{{2610042, 1}}, []ExpertMaterial567{{2600029, 1}}},
	2600084:  {4, 1, []ExpertMaterial567{{2610042, 1}}, []ExpertMaterial567{{2600030, 1}}},
	2600085:  {4, 1, []ExpertMaterial567{{2610042, 1}}, []ExpertMaterial567{{2600031, 1}}},
	2600086:  {4, 1, []ExpertMaterial567{{2610042, 1}}, []ExpertMaterial567{{2600032, 1}}},
	2600087:  {4, 2, []ExpertMaterial567{{2610042, 4}, {2610031, 1}}, []ExpertMaterial567{{2600033, 1}}},
	2600088:  {4, 2, []ExpertMaterial567{{2610042, 3}, {2610031, 1}}, []ExpertMaterial567{{2600034, 1}}},
	2600089:  {4, 2, []ExpertMaterial567{{2610042, 3}, {2610031, 1}}, []ExpertMaterial567{{2600035, 1}}},
	2600090:  {4, 2, []ExpertMaterial567{{2610042, 3}, {2610031, 1}}, []ExpertMaterial567{{2600036, 1}}},
	2600091:  {4, 3, []ExpertMaterial567{{2610042, 5}, {2610031, 1}}, []ExpertMaterial567{{2600037, 1}}},
	2600092:  {4, 3, []ExpertMaterial567{{2610042, 5}, {2610031, 1}}, []ExpertMaterial567{{2600038, 1}}},
	2600093:  {4, 3, []ExpertMaterial567{{2610042, 6}, {2610031, 1}}, []ExpertMaterial567{{2600039, 1}}},
	2600094:  {4, 3, []ExpertMaterial567{{2610042, 5}, {2610031, 1}}, []ExpertMaterial567{{2600040, 1}}},
	2600095:  {4, 4, []ExpertMaterial567{{2610043, 3}, {2610032, 1}}, []ExpertMaterial567{{2600041, 1}}},
	2600096:  {4, 4, []ExpertMaterial567{{2610043, 3}, {2610032, 1}}, []ExpertMaterial567{{2600042, 1}}},
	2600097:  {4, 4, []ExpertMaterial567{{2610043, 2}, {2610032, 1}}, []ExpertMaterial567{{2600043, 1}}},
	2600098:  {4, 4, []ExpertMaterial567{{2610043, 3}, {2610032, 1}}, []ExpertMaterial567{{2600044, 1}}},
	2600099:  {4, 7, []ExpertMaterial567{{2610044, 5}, {2610033, 1}}, []ExpertMaterial567{{2600045, 1}}},
	2600100:  {4, 5, []ExpertMaterial567{{2610043, 5}, {2610032, 1}}, []ExpertMaterial567{{2600046, 1}}},
	2600101:  {4, 5, []ExpertMaterial567{{2610043, 4}, {2610032, 1}}, []ExpertMaterial567{{2600047, 1}}},
	2600102:  {4, 6, []ExpertMaterial567{{2610044, 3}, {2610033, 1}}, []ExpertMaterial567{{2600048, 1}}},
	2600103:  {4, 6, []ExpertMaterial567{{2610044, 3}, {2610033, 1}}, []ExpertMaterial567{{2600049, 1}}},
	2600104:  {4, 6, []ExpertMaterial567{{2610044, 3}, {2610033, 1}}, []ExpertMaterial567{{2600050, 1}}},
	2600105:  {4, 7, []ExpertMaterial567{{2610044, 5}, {2610033, 1}, {3262, 5}}, []ExpertMaterial567{{2600051, 1}}},
	2600106:  {4, 5, []ExpertMaterial567{{2610043, 5}, {2610032, 1}}, []ExpertMaterial567{{2600052, 1}}},
	2600107:  {4, 7, []ExpertMaterial567{{2610044, 5}, {2610033, 1}, {3262, 5}}, []ExpertMaterial567{{2600053, 1}}},
	2600146:  {4, 1, []ExpertMaterial567{{2610042, 3}, {2610030, 1}}, []ExpertMaterial567{{2610039, 1}}},
	2600147:  {4, 1, []ExpertMaterial567{{2610043, 3}, {2610030, 1}}, []ExpertMaterial567{{2610040, 1}}},
	2600148:  {4, 1, []ExpertMaterial567{{2610044, 3}, {2610030, 1}}, []ExpertMaterial567{{2610041, 1}}},
	2600278:  {4, 8, []ExpertMaterial567{{2610043, 5}, {2610032, 1}}, []ExpertMaterial567{{2600258, 1}}},
	2600279:  {4, 8, []ExpertMaterial567{{2610043, 5}, {2610032, 1}}, []ExpertMaterial567{{2600259, 1}}},
	2600280:  {4, 8, []ExpertMaterial567{{2610043, 5}, {2610032, 1}}, []ExpertMaterial567{{2600260, 1}}},
	2600281:  {4, 8, []ExpertMaterial567{{2610043, 5}, {2610032, 1}, {3262, 5}}, []ExpertMaterial567{{2600261, 1}}},
	2600282:  {4, 9, []ExpertMaterial567{{2610044, 7}, {2610033, 1}, {3262, 5}}, []ExpertMaterial567{{2600262, 1}}},
	2600283:  {4, 9, []ExpertMaterial567{{2610044, 7}, {2610033, 1}, {3262, 5}}, []ExpertMaterial567{{2600263, 1}}},
	2600284:  {4, 9, []ExpertMaterial567{{2610044, 7}, {2610033, 1}, {3262, 5}}, []ExpertMaterial567{{2600264, 1}}},
	2600285:  {4, 9, []ExpertMaterial567{{2610044, 7}, {2610033, 1}, {3262, 5}}, []ExpertMaterial567{{2600265, 1}}},
	2600497:  {4, 5, []ExpertMaterial567{{3167, 100}, {3262, 600}, {2610040, 5}}, []ExpertMaterial567{{22236, 1}}},
	2600498:  {4, 9, []ExpertMaterial567{{3167, 200}, {3262, 800}, {2610041, 3}}, []ExpertMaterial567{{440354, 1}}},
	2600499:  {4, 3, []ExpertMaterial567{{2610042, 3}, {2610031, 2}, {2610035, 3}}, []ExpertMaterial567{{2600471, 1}}},
	2600500:  {4, 6, []ExpertMaterial567{{2610042, 5}, {2610032, 2}, {2610035, 5}}, []ExpertMaterial567{{2600472, 1}}},
	2600501:  {4, 9, []ExpertMaterial567{{2610043, 3}, {2610032, 2}, {2610035, 7}}, []ExpertMaterial567{{2600473, 1}}},
	2600502:  {4, 1, []ExpertMaterial567{{3166, 10}, {3037, 300}}, []ExpertMaterial567{{2600474, 1}}},
	2600503:  {4, 3, []ExpertMaterial567{{2600474, 1}, {3037, 400}, {3034, 200}}, []ExpertMaterial567{{2600475, 1}}},
	2600504:  {4, 5, []ExpertMaterial567{{2600475, 1}, {3037, 500}, {3033, 200}}, []ExpertMaterial567{{2600476, 1}}},
	2600505:  {4, 7, []ExpertMaterial567{{2600476, 1}, {3037, 600}, {3036, 200}}, []ExpertMaterial567{{2600477, 1}}},
	2600506:  {4, 9, []ExpertMaterial567{{2600477, 1}, {3037, 700}, {3035, 200}}, []ExpertMaterial567{{2600478, 1}}},
	2600615:  {4, 11, []ExpertMaterial567{{2610048, 12}, {2610047, 1}, {3262, 5}}, []ExpertMaterial567{{2600578, 1}}},
	2600616:  {4, 10, []ExpertMaterial567{{2610044, 9}, {2610033, 1}, {3262, 5}}, []ExpertMaterial567{{2600579, 1}}},
	2600617:  {4, 11, []ExpertMaterial567{{2610048, 11}, {2610047, 1}, {3262, 5}}, []ExpertMaterial567{{2600580, 1}}},
	2600618:  {4, 10, []ExpertMaterial567{{2610044, 11}, {2610033, 1}, {3262, 5}}, []ExpertMaterial567{{2600581, 1}}},
	2600619:  {4, 10, []ExpertMaterial567{{2610044, 11}, {2610033, 1}, {3262, 5}}, []ExpertMaterial567{{2600582, 1}}},
	2600620:  {4, 11, []ExpertMaterial567{{2600478, 1}, {3035, 200}, {3037, 800}}, []ExpertMaterial567{{2600549, 1}}},
	2600155:  {4, 5, []ExpertMaterial567{{2610043, 5}, {2610032, 1}}, []ExpertMaterial567{{2600154, 1}}},
	10015713: {4, 11, []ExpertMaterial567{{2610048, 13}, {2610047, 1}, {3262, 5}}, []ExpertMaterial567{{10015719, 1}}},
	10015714: {4, 11, []ExpertMaterial567{{2610048, 14}, {2610047, 1}, {3262, 5}}, []ExpertMaterial567{{10015721, 1}}},
	10015715: {4, 11, []ExpertMaterial567{{2610048, 15}, {2610047, 1}, {3262, 5}}, []ExpertMaterial567{{10015717, 1}}},
	10015716: {4, 4, []ExpertMaterial567{{2610043, 3}, {2610032, 1}, {2610015, 5}}, []ExpertMaterial567{{10015718, 1}}},
	10015722: {4, 11, []ExpertMaterial567{{2610048, 14}, {2610047, 1}, {3262, 5}}, []ExpertMaterial567{{10015720, 1}}},
	2600137:  {2, 1, []ExpertMaterial567{{2610024, 1}, {3166, 10}}, []ExpertMaterial567{{2610030, 1}}},
	2600576:  {2, 11, []ExpertMaterial567{{2600467, 1}, {3037, 800}, {3034, 200}}, []ExpertMaterial567{{2600547, 1}}},
	2600054:  {2, 1, []ExpertMaterial567{{2610024, 1}}, []ExpertMaterial567{{2600000, 1}}},
	2600055:  {2, 1, []ExpertMaterial567{{2610024, 1}}, []ExpertMaterial567{{2600001, 1}}},
	2600056:  {2, 2, []ExpertMaterial567{{2610024, 1}, {2610027, 1}}, []ExpertMaterial567{{2600002, 1}}},
	2600057:  {2, 2, []ExpertMaterial567{{2610024, 1}, {2610025, 1}}, []ExpertMaterial567{{2600003, 1}}},
	2600058:  {2, 3, []ExpertMaterial567{{2610024, 1}, {2610027, 2}}, []ExpertMaterial567{{2600004, 1}}},
	2600059:  {2, 3, []ExpertMaterial567{{2610024, 1}, {2610025, 2}}, []ExpertMaterial567{{2600005, 1}}},
	2600060:  {2, 3, []ExpertMaterial567{{2610024, 1}, {2610027, 2}}, []ExpertMaterial567{{2600006, 1}}},
	2600061:  {2, 3, []ExpertMaterial567{{2610024, 1}, {2610025, 2}}, []ExpertMaterial567{{2600007, 1}}},
	2600064:  {2, 4, []ExpertMaterial567{{2610024, 1}, {2610035, 10}}, []ExpertMaterial567{{2600010, 1}}},
	2600065:  {2, 4, []ExpertMaterial567{{2610024, 1}, {1047, 1}}, []ExpertMaterial567{{2600011, 1}}},
	2600066:  {2, 5, []ExpertMaterial567{{2610024, 2}, {2610027, 3}}, []ExpertMaterial567{{2600012, 1}}},
	2600067:  {2, 5, []ExpertMaterial567{{2610024, 2}, {2610025, 3}}, []ExpertMaterial567{{2600013, 1}}},
	2600068:  {2, 5, []ExpertMaterial567{{2610024, 1}, {2610038, 1}}, []ExpertMaterial567{{2600014, 1}}},
	2600069:  {2, 5, []ExpertMaterial567{{2610024, 2}, {2610027, 3}}, []ExpertMaterial567{{2600015, 1}}},
	2600070:  {2, 5, []ExpertMaterial567{{2610024, 2}, {2610025, 3}}, []ExpertMaterial567{{2600016, 1}}},
	2600071:  {2, 6, []ExpertMaterial567{{2610024, 10}, {2610034, 4}}, []ExpertMaterial567{{2600017, 1}}},
	2600072:  {2, 6, []ExpertMaterial567{{2610024, 10}, {2610034, 2}, {2610041, 2}}, []ExpertMaterial567{{2600018, 1}}},
	2600074:  {2, 6, []ExpertMaterial567{{2610024, 10}, {2610035, 2}}, []ExpertMaterial567{{2600020, 1}}},
	2600076:  {2, 7, []ExpertMaterial567{{2610024, 10}, {2610038, 2}}, []ExpertMaterial567{{2600022, 1}}},
	2600077:  {2, 7, []ExpertMaterial567{{2610024, 20}, {2610036, 1}, {10015515, 1}}, []ExpertMaterial567{{2600023, 1}}},
	2600078:  {2, 7, []ExpertMaterial567{{2610024, 20}, {2610037, 1}, {10015515, 1}}, []ExpertMaterial567{{2600024, 1}}},
	2600079:  {2, 7, []ExpertMaterial567{{2610024, 20}, {3262, 10}, {2610041, 5}}, []ExpertMaterial567{{2600025, 1}}},
	2600080:  {2, 7, []ExpertMaterial567{{2610024, 20}, {2610038, 1}, {10015515, 3}, {3262, 3}}, []ExpertMaterial567{{2600026, 1}}},
	2600081:  {2, 7, []ExpertMaterial567{{2610024, 10}, {2610035, 10}, {2610041, 1}}, []ExpertMaterial567{{2600027, 1}}},
	2600082:  {2, 7, []ExpertMaterial567{{2610024, 20}, {2610038, 3}, {10015515, 2}, {3262, 3}}, []ExpertMaterial567{{2600028, 1}}},
	2600286:  {2, 8, []ExpertMaterial567{{2610024, 3}, {2610027, 5}}, []ExpertMaterial567{{2600251, 1}}},
	2600287:  {2, 8, []ExpertMaterial567{{2610024, 3}, {2610025, 5}}, []ExpertMaterial567{{2600252, 1}}},
	2600290:  {2, 9, []ExpertMaterial567{{2610024, 3}, {2610027, 5}}, []ExpertMaterial567{{2600255, 1}}},
	2600291:  {2, 9, []ExpertMaterial567{{2610024, 3}, {2610025, 5}}, []ExpertMaterial567{{2600256, 1}}},
	2600292:  {2, 9, []ExpertMaterial567{{2610024, 1}, {2610025, 1}}, []ExpertMaterial567{{2600257, 1}}},
	2600487:  {2, 5, []ExpertMaterial567{{3167, 100}, {3262, 600}, {2610030, 150}}, []ExpertMaterial567{{22234, 1}}},
	2600488:  {2, 9, []ExpertMaterial567{{3167, 200}, {3262, 800}, {2610030, 200}}, []ExpertMaterial567{{440352, 1}}},
	2600492:  {2, 1, []ExpertMaterial567{{3166, 10}, {3037, 300}}, []ExpertMaterial567{{2600463, 1}}},
	2600493:  {2, 3, []ExpertMaterial567{{2600463, 1}, {3037, 400}, {3034, 200}}, []ExpertMaterial567{{2600464, 1}}},
	2600494:  {2, 5, []ExpertMaterial567{{2600464, 1}, {3037, 500}, {3033, 200}}, []ExpertMaterial567{{2600465, 1}}},
	2600495:  {2, 7, []ExpertMaterial567{{2600465, 1}, {3037, 600}, {3036, 200}}, []ExpertMaterial567{{2600466, 1}}},
	2600496:  {2, 9, []ExpertMaterial567{{2600466, 1}, {3037, 700}, {3035, 200}}, []ExpertMaterial567{{2600467, 1}}},
	2600563:  {2, 10, []ExpertMaterial567{{2610024, 4}, {2610027, 6}}, []ExpertMaterial567{{2600551, 1}}},
	2600564:  {2, 10, []ExpertMaterial567{{2610024, 4}, {2610025, 6}}, []ExpertMaterial567{{2600552, 1}}},
	2600567:  {2, 10, []ExpertMaterial567{{2610024, 4}, {2610027, 6}}, []ExpertMaterial567{{2600555, 1}}},
	2600568:  {2, 10, []ExpertMaterial567{{2610024, 4}, {2610025, 6}}, []ExpertMaterial567{{2600556, 1}}},
	2600569:  {2, 11, []ExpertMaterial567{{2610024, 5}, {2610027, 7}}, []ExpertMaterial567{{2600557, 1}}},
	2600570:  {2, 11, []ExpertMaterial567{{2610024, 5}, {2610025, 7}}, []ExpertMaterial567{{2600558, 1}}},
	2600573:  {2, 11, []ExpertMaterial567{{2610024, 5}, {2610027, 7}}, []ExpertMaterial567{{2600561, 1}}},
	2600574:  {2, 11, []ExpertMaterial567{{2610024, 5}, {2610025, 7}}, []ExpertMaterial567{{2600562, 1}}},
	2600073:  {2, 6, []ExpertMaterial567{{2600655, 1}, {3037, 60}}, []ExpertMaterial567{{2600656, 1}}},
	2600138:  {2, 2, []ExpertMaterial567{{2610024, 1}, {2610013, 2}}, []ExpertMaterial567{{2610031, 1}}},
	2600139:  {2, 3, []ExpertMaterial567{{2610024, 1}, {2610013, 3}}, []ExpertMaterial567{{2610032, 1}}},
	2600140:  {2, 6, []ExpertMaterial567{{2610024, 1}, {2610013, 4}}, []ExpertMaterial567{{2610033, 1}}},
	2600577:  {2, 10, []ExpertMaterial567{{2610024, 3}, {2610013, 5}}, []ExpertMaterial567{{2610047, 1}}},
	10015549: {2, 11, []ExpertMaterial567{{2610024, 5}, {3262, 1}}, []ExpertMaterial567{{10015551, 1}}},
	10015550: {2, 11, []ExpertMaterial567{{2610024, 10}, {3262, 1}}, []ExpertMaterial567{{10015552, 1}}},
	2600062:  {2, 4, []ExpertMaterial567{{2610024, 2}, {2610027, 3}}, []ExpertMaterial567{{2600008, 1}}},
	2600063:  {2, 4, []ExpertMaterial567{{2610024, 2}, {2610025, 3}}, []ExpertMaterial567{{2600009, 1}}},
	2600149:  {2, 1, []ExpertMaterial567{{2610024, 1}, {2610027, 1}}, []ExpertMaterial567{{1110, 1}}},
	2600150:  {2, 1, []ExpertMaterial567{{2610024, 1}, {2610025, 1}}, []ExpertMaterial567{{1116, 1}}},
	2600151:  {2, 2, []ExpertMaterial567{{2610024, 1}, {2610027, 2}}, []ExpertMaterial567{{1111, 1}}},
	2600152:  {2, 2, []ExpertMaterial567{{2610024, 1}, {2610025, 2}}, []ExpertMaterial567{{1117, 1}}},
	2600288:  {2, 8, []ExpertMaterial567{{2610024, 4}, {2610027, 4}}, []ExpertMaterial567{{2600253, 1}}},
	2600289:  {2, 8, []ExpertMaterial567{{2610024, 4}, {2610025, 4}}, []ExpertMaterial567{{2600254, 1}}},
	2600565:  {2, 10, []ExpertMaterial567{{2610024, 5}, {2610027, 5}}, []ExpertMaterial567{{2600553, 1}}},
	2600566:  {2, 10, []ExpertMaterial567{{2610024, 5}, {2610025, 5}}, []ExpertMaterial567{{2600554, 1}}},
	2600571:  {2, 11, []ExpertMaterial567{{2610024, 10}, {2610027, 6}}, []ExpertMaterial567{{2600559, 1}}},
	2600572:  {2, 11, []ExpertMaterial567{{2610024, 10}, {2610025, 6}}, []ExpertMaterial567{{2600560, 1}}},
}

// Quote an owned, learned and qualified recipe against the current script.
// A newer wire is required before exposing the production transaction.
func ExpertCraftQuote567(id uint32, state ExpertInitial, level byte) (ExpertCraftRule567, error) {
	rule, ok := expertCraftRules567[id]
	if !ok || rule.Kind != state.Type || ExpertLevel567(state, level) < rule.Required {
		return ExpertCraftRule567{}, fmt.Errorf("recipe not qualified")
	}
	projected := ProjectExpert567(state, level)
	for _, known := range projected.Recipes {
		if known == id {
			return rule, nil
		}
	}
	return ExpertCraftRule567{}, fmt.Errorf("recipe is not learned")
}

// Current EXJ compound rate tables: recipe-level difference -2/ -1 / 0
// is 100% with these experience ranges. Higher-level attempts are deliberately
// refused by ExpertCraftQuote567 until the native qualification route is known.
func ExpertCraftGuaranteedExperience567(rule ExpertCraftRule567, id uint32, state ExpertInitial, level byte) (uint32, uint32, error) {
	current := ExpertLevel567(state, level)
	if current < rule.Required {
		return 0, 0, fmt.Errorf("insufficient profession level")
	}
	switch rule.Kind {
	case 2, 4:
		delta := int(current) - int(rule.Required)
		if delta > 2 {
			return 0, 0, fmt.Errorf("unverified craft level difference")
		}
		if delta == 2 {
			return 0, 0, nil
		}
		if delta == 1 {
			return 0, 1, nil
		}
		if rule.Kind == 2 {
			return 1, 2, nil
		}
		return 2, 4, nil
	case 1:
		for _, known := range []uint32{2600507, 2600508, 2600141, 2600142, 2600143, 2600144, 2600145, 2600512, 2600513, 2600514, 2600515, 2600516, 2600653} {
			if id == known {
				return 0, 1, nil
			}
		}
	}
	return 0, 0, fmt.Errorf("unsupported craft proficiency rule")
}
func AddExpertExperience567(state ExpertInitial, level byte, gain uint32) ExpertInitial {
	cap := uint64(expertXP567[len(expertXP567)-1])
	if uint64(state.Experience) > cap {
		cap = uint64(state.Experience)
	}
	xp := uint64(state.Experience) + uint64(gain)
	if xp > cap {
		xp = cap
	}
	state.Experience = uint32(xp)
	return ProjectExpert567(state, level)
}
