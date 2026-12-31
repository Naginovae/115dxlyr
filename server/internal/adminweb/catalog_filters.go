package adminweb

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// The index exposes only [weapon] as the item kind. The directory directly
// under weapon is the script's family. Names are not a reliable substitute
// (e.g. the same name occurs in every 115 weapon family).
type catalogPart struct {
	Mode, Group, Key, Label string
}

var itemParts = []catalogPart{
	{"weapon", "鬼剑士 / 黑暗武士 / 守护者", "katana", "太刀"},
	{"weapon", "鬼剑士 / 黑暗武士 / 守护者", "hsword", "巨剑"},
	{"weapon", "鬼剑士 / 黑暗武士 / 守护者", "ssword", "短剑"},
	{"weapon", "鬼剑士 / 黑暗武士 / 守护者", "beamsword", "光剑"},
	{"weapon", "鬼剑士 / 黑暗武士 / 守护者", "club", "钝器"},
	{"weapon", "格斗家", "knuckle", "手套"},
	{"weapon", "格斗家", "gauntlet", "臂铠"},
	{"weapon", "格斗家", "claw", "爪"},
	{"weapon", "格斗家", "boxglove", "拳套"},
	{"weapon", "格斗家", "tonfa", "东方棍"},
	{"weapon", "神枪手", "revolver", "左轮枪"},
	{"weapon", "神枪手", "automatic", "自动手枪"},
	{"weapon", "神枪手", "musket", "步枪"},
	{"weapon", "神枪手", "hcannon", "手炮"},
	{"weapon", "神枪手", "bowgun", "手弩"},
	{"weapon", "魔法师 / 缔造者", "spear", "矛"},
	{"weapon", "魔法师 / 缔造者", "pole", "棍棒"},
	{"weapon", "魔法师 / 缔造者", "rod", "魔杖"},
	{"weapon", "魔法师 / 缔造者", "staff", "法杖"},
	{"weapon", "魔法师 / 缔造者", "broom", "扫把"},
	{"weapon", "圣职者", "cross", "光杖（十字架）"},
	{"weapon", "圣职者", "rosary", "念珠"},
	{"weapon", "圣职者", "totem", "图腾"},
	{"weapon", "圣职者", "scythe", "镰刀"},
	{"weapon", "圣职者", "axe", "战斧"},
	{"weapon", "暗夜使者", "dagger", "匕首"},
	{"weapon", "暗夜使者", "twinsword", "双剑"},
	{"weapon", "暗夜使者", "wand", "手杖"},
	{"weapon", "暗夜使者", "chakraweapon", "苦无"},
	{"weapon", "魔枪士", "pike", "长枪"},
	{"weapon", "魔枪士", "halberd", "战戟"},
	{"weapon", "魔枪士", "beamspear", "光枪"},
	{"weapon", "魔枪士", "javelin", "暗矛"},
	{"weapon", "枪剑士", "sblade", "小太刀"},
	{"weapon", "枪剑士", "lblade", "长刀"},
	{"weapon", "枪剑士", "mswd", "重剑"},
	{"weapon", "枪剑士", "coreswd", "源力剑"},
	{"weapon", "弓箭手", "lbow", "玄机弓"},
	{"weapon", "弓箭手", "sbow", "神弦弓"},
	{"weapon", "弓箭手", "cbow", "强攻弩"},
	{"weapon", "弓箭手", "ebow", "妖影弓"},
	{"weapon", "弓箭手", "pbow", "嵌合弓"},
	{"weapon", "协战师", "anchor", "枪锚"},
	{"armor", "防具", "coat", "上衣"},
	{"armor", "防具", "pants", "下装"},
	{"armor", "防具", "shoulder", "头肩"},
	{"armor", "防具", "waist", "腰带"},
	{"armor", "防具", "shoes", "鞋"},
	{"jewelry", "首饰", "amulet", "项链"},
	{"jewelry", "首饰", "wrist", "手镯"},
	{"jewelry", "首饰", "ring", "戒指"},
	{"special", "特殊装备", "support", "辅助装备"},
	{"special", "特殊装备", "magic stone", "魔法石"},
	{"special", "特殊装备", "earring", "耳环"},
	{"title", "称号", "title name", "称号"},
	{"avatar", "装扮", "hat avatar", "帽子"},
	{"avatar", "装扮", "hair avatar", "头部"},
	{"avatar", "装扮", "face avatar", "脸部"},
	{"avatar", "装扮", "breast avatar", "胸部"},
	{"avatar", "装扮", "coat avatar", "上衣"},
	{"avatar", "装扮", "pants avatar", "下装"},
	{"avatar", "装扮", "waist avatar", "腰部"},
	{"avatar", "装扮", "shoes avatar", "鞋"},
	{"avatar", "装扮", "skin avatar", "皮肤"},
	{"avatar", "装扮", "weapon avatar", "武器装扮"},
	{"avatar", "装扮", "aurora avatar", "光环"},
	{"avatar", "装扮", "aura skin avatar", "光环皮肤"},
	{"pet", "宠物", "creature", "宠物本体"},
	{"pet", "宠物", "artifact red", "红色宠物装备"},
	{"pet", "宠物", "artifact blue", "蓝色宠物装备"},
	{"pet", "宠物", "artifact green", "绿色宠物装备"},
}

var armorFabrics = map[string]string{
	"cloth": "布甲", "leather": "皮甲", "larmor": "轻甲", "harmor": "重甲", "plate": "板甲", "etc": "其他材质",
}

var jobTags = []string{
	"swordman", "fighter", "gunner", "mage", "priest", "at gunner", "thief", "at fighter", "at mage",
	"demonic swordman", "creator mage", "at swordman", "knight", "demonic lancer", "at priest", "gun blader", "archer", "imperial knight",
}

var partIndex = func() map[string]catalogPart {
	out := make(map[string]catalogPart, len(itemParts))
	for _, p := range itemParts {
		out[p.Key] = p
	}
	return out
}()

func partLabel(v Item) string {
	if v.Stackable {
		return ""
	}
	key := strings.Trim(v.Kind, "[]")
	source := strings.ToLower(strings.ReplaceAll(v.Source, `\`, "/"))
	folder := ""
	if n := strings.LastIndexByte(source, '/'); n >= 0 {
		folder = source[strings.LastIndexByte(source[:n], '/')+1 : n]
	}
	if key == "weapon" {
		key = folder
	}
	p := partIndex[key]
	if p.Mode == "armor" && armorFabrics[folder] != "" {
		return armorFabrics[folder] + " · " + p.Label
	}
	if p.Mode == "avatar" {
		return "装扮 · " + p.Label
	}
	return p.Label
}

func (p catalogPart) matches(mode string) bool {
	return mode == "" || mode == "all" || mode == "mail" || mode == p.Mode ||
		mode == "equipment" && p.Mode != "avatar" && p.Mode != "pet"
}

func (p catalogPart) condition() (string, string) {
	if p.Mode == "weapon" {
		return `i.stackable=0 AND i.kind='[weapon]' AND instr(lower(replace(i.source,'\','/')),?)>0`, "/weapon/" + p.Key + "/"
	}
	return "i.stackable=0 AND i.kind=?", "[" + p.Key + "]"
}

func detailFilter(params url.Values, mode string, extended bool) (string, []any, error) {
	var suffix string
	var args []any
	if key := params.Get("part"); key != "" {
		p, ok := partIndex[key]
		if !ok || !p.matches(mode) {
			return "", nil, fmt.Errorf("无效的物品细分类别")
		}
		where, arg := p.condition()
		suffix += " AND " + where
		args = append(args, arg)
	}
	if key := params.Get("fabric"); key != "" {
		if armorFabrics[key] == "" || mode != "armor" && partIndex[params.Get("part")].Mode != "armor" {
			return "", nil, fmt.Errorf("无效的防具材质")
		}
		suffix += ` AND instr(lower(replace(i.source,'\','/')),?)>0`
		args = append(args, "/"+key+"/")
	}
	if job := params.Get("job"); job != "" {
		if !extended || !slices.Contains(jobTags, job) {
			return "", nil, fmt.Errorf("无效的职业或当前目录没有职业数据")
		}
		suffix += " AND (instr(d.jobs,'[all]')>0 OR instr(d.jobs,?)>0)"
		args = append(args, "["+job+"]")
	}
	return suffix, args, nil
}
