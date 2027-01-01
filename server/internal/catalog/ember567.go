package catalog

import (
	"crypto/sha256"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
)

const Ember567Content uint16 = 40
const Ember567Channel uint16 = 130
const Ember567Counter uint32 = 100005302
const ember567Checksum = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"

var ember567LocalHashes = map[string]string{
	"100005302.dgn.raw.json": "6c6f390dbc76c7305f8bbd55e8d8a7bdc41c0e8b6ba56f60c9fcdc3a5bb19b6f",
	"100005303.dgn.raw.json": "994d217629ee72954e75193e532b4074a7411275af445e0395de85e9227c5a6d",
	"100005304.dgn.raw.json": "971d0173723f229b3c89563af89b868d320bc8a3c794767408c2b9b9709a7901",
	"100005305.dgn.raw.json": "7bf2915cce1b0978780098953f5e85088804fc2cb67e8a1be193cca7c03043f7",
	"100005306.dgn.raw.json": "d8f95b1f539e7e03271de983d916ee0e220087c7464e207bd0b09791fca71ba2",
	"100005307.dgn.raw.json": "310a0841207df8e6b863b3818b8fa1d4a4af16647cc85a3d228e87f45d6ec93c",
	"100005308.dgn.raw.json": "bfd6169d8f3afeb09b22ccada36b397de2220b97e8e0e529d7635057da333801",
	"100005309.dgn.raw.json": "84311796ec229e3032d4b4c8070bcf0b32777789ad7ae3b83fad8fbcb376ab8e",
	"100005310.dgn.raw.json": "4d24d7fe3594d45d32cbeac40fc93bd405d31bd1560e7cf31f31f10c56f45680",
	"100005311.dgn.raw.json": "0fb30688d9c75d3d0b7ffdcd406c3bc4f884e5163679d1660408346801b72e74",
	"100005312.dgn.raw.json": "6cfd66d8d79e11f905877391e68091abe2af7338c38b429b8426809d3755b9f6",
	"100005313.dgn.raw.json": "3fbadb6be2662493de26486454cd960d2ca0379d28092e7741031eed711d6f77",
	"100017979.map.raw.json": "c27053e0fdbd60c6430752b6d463639145dc3e9eb08fa9d8de4652dfb727d1fb",
	"100017980.map.raw.json": "e710afa0f345c11cc8a77bc80458f355423b220757e43c90e7b8cdb9eb27dac2",
	"100017981.map.raw.json": "2522bc6189a9a550befbf1d1a111c6908eebae3c915f0c211a3eeaf463c2b7de",
	"100017982.map.raw.json": "60a94a86a13dfc59fccb2814e29db619a5a495e7f1dccfca8d56261fd69cd03f",
	"100017983.map.raw.json": "042a1b0f9f77dcf7f2df047226fddd030eca92d07bba3ad5515722151739276c",
	"100017984.map.raw.json": "dd7ae4b15ae09fc96c1beb7e435615a9095205202494116d2023c4a5db592075",
	"100017985.map.raw.json": "968f029c9c8f3c2b4121379fbe8bd5ee25f5609bd372245952b208f714628262",
	"100017986.map.raw.json": "1bf7bf69167a2d4afcacf92a4d622f9bb2819b571f8af568ef5cd68600f4faaa",
	"100017987.map.raw.json": "d5c67279559b85d3cda7de7643673b69244023681633ae67160f796b11634f92",
	"100017988.map.raw.json": "6d882287bb9adc336998efbb03c7d85e509c5fcd9639bc2faa1483c4cbb4afef",
	"100017989.map.raw.json": "c73d9a8170243bcf33bf08af530abadf2bfe6bf09ffd2c6b2e445d9b945a8689",
	"100017990.map.raw.json": "63c701e5107f2e3974bc05909c06ef195f7ea7d9b62e8064dd4702f39f5d7f91",
	"10424520.json":          "a5ec622bfbab1bf8feffde722ea1ad9e26f7e31d8e5f12d05715961e12388982",
	"10424634.json":          "33a84983d57212c0fa9a1871bb573f60f1aaa884c99f7d31e49b43a46043fc1f",
	"augment.json":           "7164a33c71af92fc99f88e42b9951ec66c9c49d2b08a22aad7d3065e3e4db201",
	"fame.json":              "f873b2e83072489f3cc2052be4e22b146abf5250b1cfc1ba73bebb9fd03eb572",
	"keys.json":              "52dca0e6aaa99268e5a7937a3f8835bfa6dc2ef7dbcf10d13dd931f7de2c1620",
	"main.json":              "3556a7e93eef479141b354cece9cba8040bb3ae74bbe3d9391d44ee607dfb321",
}

func emberReadSource567(dir, name string) ([]byte, error) {
	expected, ok := ember567LocalHashes[name]
	if !ok || dir == "" {
		return nil, fmt.Errorf("unverified ember resource %s", name)
	}
	b, e := os.ReadFile(filepath.Join(dir, name))
	if e != nil {
		return nil, e
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != expected {
		return nil, fmt.Errorf("ember resource hash mismatch %s", name)
	}
	return b, nil
}

type EmberRoute567 struct {
	ID, Weight, Bonus uint32
	Dungeons          []uint32
}
type EmberCardEffect567 struct {
	Type, Subtype string
	Key           string
	Value         float64
}
type EmberCard567 struct {
	ID, Grade, Duplicate, Role, Key uint32
	Effects                         []EmberCardEffect567
}
type EmberKey567 struct {
	Index, Object, HotKey, Cooldown  uint32
	Equipment                        bool
	KeyType, EnableWhen, EnableState string
	DisableStates                    []string
}
type EmberRules567 struct {
	Keys                                                                          []EmberKey567
	Fame, Level, Basis, Weekly, TimeLimit, CardTimeout, Booster, Currency, Reward uint32
	Recruit, Wait                                                                 ConquestArea
	Routes                                                                        []EmberRoute567
	Stages                                                                        map[uint32]Dungeon
	Cards                                                                         map[uint32]EmberCard567
	Weights                                                                       map[uint32]uint32
}
type emberCell567 struct {
	Tag    uint8
	Number float64
	Text   string
}
type emberRecord567 struct {
	Index, Parent int
	Name          string
	Cells         []emberCell567
}
type emberTable567 struct {
	Path, Sha256 string
	Records      []emberRecord567
}

func emberTableRead567(dir, name, hash string) (emberTable567, error) {
	var t emberTable567
	b, e := emberReadSource567(dir, name+".json")
	if e != nil {
		return t, e
	}
	if e = json.Unmarshal(b, &t); e != nil {
		return t, e
	}
	if t.Sha256 != hash {
		return t, fmt.Errorf("ember source hash mismatch")
	}
	return t, nil
}
func (t emberTable567) children(parent int, name string) []emberRecord567 {
	var out []emberRecord567
	for _, r := range t.Records {
		if r.Parent == parent && r.Name == "["+name+"]" {
			out = append(out, r)
		}
	}
	return out
}
func (t emberTable567) field(parent int, name string) emberRecord567 {
	r := t.children(parent, name)
	if len(r) == 1 {
		return r[0]
	}
	return emberRecord567{Index: -2}
}
func (t emberTable567) numbers(parent int, name string) []uint32 {
	var out []uint32
	for _, x := range t.field(parent, name).Cells {
		if x.Tag != 4 || float64(uint32(x.Number)) != x.Number {
			return nil
		}
		out = append(out, uint32(x.Number))
	}
	return out
}
func (t emberTable567) n(parent int, name string) uint32 {
	r := t.numbers(parent, name)
	if len(r) == 1 {
		return r[0]
	}
	return 0
}
func (t emberTable567) text(parent int, name string) string {
	r := t.field(parent, name)
	if len(r.Cells) == 1 {
		return r.Cells[0].Text
	}
	return ""
}
func emberRaw567(dir, file, path string) (Script, error) {
	var cells []struct {
		Kind byte
		Bits int32
		Text string
	}
	b, e := emberReadSource567(dir, file+".json")
	if e != nil {
		return Script{}, e
	}
	if e = json.Unmarshal(b, &cells); e != nil {
		return Script{}, e
	}
	s := Script{Path: path}
	h := sha256.New()
	var row [5]byte
	for _, x := range cells {
		c := pvf.Token{Type: x.Kind, Value: x.Bits, Text: x.Text}
		if c.Type == 8 {
			c.Reference = x.Text
			c.Text = ""
		}
		s.Cells = append(s.Cells, c)
		row[0] = x.Kind
		binary.LittleEndian.PutUint32(row[1:], uint32(x.Bits))
		h.Write(row[:])
	}
	s.SHA256 = hex.EncodeToString(h.Sum(nil))
	return s, nil
}
func ImportEmber567(a *pvf.Archive, dir string) (*EmberRules567, error) {
	if a == nil || a.Snapshot().Checksum != ember567Checksum {
		return nil, fmt.Errorf("ember exact 567 cache required")
	}
	idx, e := loadRaidStartIndex(a)
	if e != nil {
		return nil, e
	}
	m, e := emberTableRead567(dir, "main", "b474f902f9c42d24dd95e8cb93173d35d6ddbf1725781fd80959611d5786c9b1")
	if e != nil {
		return nil, e
	}
	c, e := emberTableRead567(dir, "augment", "7e416298af386aab61f39ddc2752d826b46623bdee1ef996e7f1352bebf594b2")
	if e != nil {
		return nil, e
	}
	r := &EmberRules567{Level: m.n(-1, "recommand level for client"), Weekly: m.n(-1, "weekly max dungeon incount"), TimeLimit: m.n(-1, "dungeon clear limit time"), CardTimeout: m.n(-1, "select card time limit"), Booster: m.n(-1, "booster reward item index"), Currency: m.n(-1, "cs item index"), Stages: map[uint32]Dungeon{}, Cards: map[uint32]EmberCard567{}, Weights: map[uint32]uint32{}}
	area := func(name string) ConquestArea {
		v := m.numbers(-1, name)
		if len(v) != 4 {
			return ConquestArea{}
		}
		return ConquestArea{Town: v[0], Area: v[1], X: uint16(v[2]), Y: uint16(v[3])}
	}
	r.Recruit, r.Wait = area("recruiting area"), area("party waiting area")
	if r.Recruit.Town != 255 || r.Recruit.Area != 1 || r.Wait.Town != 255 || r.Wait.Area != 2 || r.Level != 115 || r.Weekly != 3 || r.TimeLimit != 1800 || r.CardTimeout != 35 || r.Booster != 10424520 || r.Currency != 10424634 || m.n(-1, "incount dungeon index") != Ember567Counter {
		return nil, fmt.Errorf("ember source rules mismatch")
	}
	mul := m.numbers(-1, "reward multiplier")
	if len(mul) != 2 || mul[0] != 1 {
		return nil, fmt.Errorf("ember reward multiplier mismatch")
	}
	r.Reward = mul[0]
	f, e := emberRaw567(dir, "fame", "etc/dungeonetc/antievilinfo.etc")
	if e != nil {
		return nil, e
	}
	for i, t := range f.Cells {
		if t.Text == "[dungeon index]" && i+5 < len(f.Cells) && f.Cells[i+1].Value == int32(Ember567Counter) && f.Cells[i+2].Text == "[channel kind]" && f.Cells[i+3].Value == int32(Ember567Channel) && f.Cells[i+4].Text == "[channel enter min fame]" {
			r.Fame = uint32(f.Cells[i+5].Value)
		}
	}
	if r.Fame != 98455 {
		return nil, fmt.Errorf("ember fame not sourced")
	}
	for _, g := range m.children(m.field(-1, "dungeon group").Index, "group") {
		if len(g.Cells) != 1 {
			return nil, fmt.Errorf("bad ember group")
		}
		d := EmberRoute567{ID: uint32(g.Cells[0].Number), Weight: m.n(g.Index, "ratio"), Bonus: m.n(g.Index, "bonus dungeon"), Dungeons: m.numbers(g.Index, "dungeon")}
		if d.Weight == 0 || len(d.Dungeons) < 4 || len(d.Dungeons) > 5 || d.Dungeons[0] != Ember567Counter {
			return nil, fmt.Errorf("invalid ember route")
		}
		r.Routes = append(r.Routes, d)
	}
	if len(r.Routes) != 16 {
		return nil, fmt.Errorf("wrong ember route count")
	}
	for _, g := range r.Routes {
		for _, id := range g.Dungeons {
			if _, ok := r.Stages[id]; ok {
				continue
			}
			if idx.dungeons[id] == "" {
				return nil, fmt.Errorf("unindexed ember dungeon")
			}
			d, e := emberRaw567(dir, fmt.Sprintf("%d.dgn.raw", id), idx.dungeons[id])
			if e != nil {
				return nil, e
			}
			if conquestValue(d.Cells, "minimum required level") != r.Level {
				return nil, fmt.Errorf("invalid ember level")
			}
			basis := conquestValue(d.Cells, "basis level")
			if basis != 145 {
				return nil, fmt.Errorf("invalid ember basis")
			}
			r.Basis = basis
			var mapID, boss uint32
			for i, t := range d.Cells {
				if t.Text == "[map specification]" && i+4 < len(d.Cells) && d.Cells[i+1].Text == "map" && d.Cells[i+2].Value == 0 && d.Cells[i+3].Value == 0 {
					mapID = uint32(d.Cells[i+4].Value)
				}
				if t.Text == "[hunt monster]" && i+1 < len(d.Cells) {
					boss = uint32(d.Cells[i+1].Value)
				}
			}
			if mapID == 0 || idx.maps[mapID] == "" || boss == 0 || idx.monsters[boss] == "" {
				return nil, fmt.Errorf("unindexed ember target")
			}
			ms, e := emberRaw567(dir, fmt.Sprintf("%d.map.raw", mapID), idx.maps[mapID])
			if e != nil {
				return nil, e
			}
			mon, e := projectMonsters(ms, int32(basis))
			if e != nil || len(mon) != 1 || mon[0].Template != boss {
				return nil, fmt.Errorf("ember map boss mismatch %d %v", mapID, e)
			}
			r.Stages[id] = Dungeon{ID: id, Source: d, MinimumLevel: r.Level, MinimumFame: r.Fame, Basis: int32(basis), NoFatigue: true, NoExperience: true, ExcludeGoldDrop: true, ClearMap: mapID, Rooms: []Room{{ID: mapID, Source: ms, Monsters: mon, BossFocusRows: []uint32{0}}}}
		}
	}
	w := c.numbers(-1, "default probability by card grade")
	if len(w) != 6 {
		return nil, fmt.Errorf("ember weights mismatch")
	}
	for i := 0; i < len(w); i += 2 {
		if w[i+1] == 0 {
			return nil, fmt.Errorf("ember zero weight")
		}
		r.Weights[w[i]] = w[i+1]
	}
	for _, a := range c.children(c.field(-1, "augment list").Index, "augment") {
		if len(c.numbers(a.Index, "index")) != 1 {
			return nil, fmt.Errorf("ember missing card id")
		}
		x := EmberCard567{ID: c.n(a.Index, "index"), Grade: c.n(a.Index, "grade"), Duplicate: max(1, c.n(a.Index, "duplicate")), Role: c.n(a.Index, "roletype"), Key: c.n(a.Index, "dgnkey")}
		if _, exists := r.Cards[x.ID]; exists || x.Duplicate == 0 || r.Weights[x.Grade] == 0 {
			return nil, fmt.Errorf("ember invalid card %d", x.ID)
		}
		for _, ef := range c.children(c.field(a.Index, "effects").Index, "effect") {
			v := c.field(ef.Index, "value").Cells
			if len(v) != 1 {
				return nil, fmt.Errorf("ember effect missing value")
			}
			x.Effects = append(x.Effects, EmberCardEffect567{Type: c.text(ef.Index, "type"), Subtype: c.text(ef.Index, "subtype"), Key: c.text(ef.Index, "key"), Value: v[0].Number})
		}
		r.Cards[x.ID] = x
	}
	var effectCount int
	for _, c := range r.Cards {
		effectCount += len(c.Effects)
	}
	if effectCount != 98 {
		return nil, fmt.Errorf("ember source effect count %d", effectCount)
	}
	keytable, e := emberTableRead567(dir, "keys", "3a64f3f51bc6faf1bf40c72cacadde6156e1408df5367fd4e9e6f9170a80fba5")
	if e != nil || len(keytable.children(-1, "dungeon key")) != 6 {
		return nil, fmt.Errorf("ember six native keys missing: %v", e)
	}
	for i, record := range keytable.children(-1, "dungeon key") {
		fields := keytable.field(record.Index, "dungeon key data").Cells
		if len(fields) != 2 && len(fields) != 4 || fields[0].Text != "index" || fields[1].Tag != 4 {
			return nil, fmt.Errorf("invalid ember key data")
		}
		k := EmberKey567{Index: uint32(i), Object: uint32(fields[1].Number), HotKey: keytable.n(record.Index, "hot key"), Cooldown: keytable.n(record.Index, "cool time"), KeyType: keytable.text(record.Index, "key type"), EnableWhen: keytable.text(record.Index, "enable when enter the dungeon"), EnableState: keytable.text(record.Index, "enable state")}
		if len(fields) == 4 {
			if fields[2].Text != "isEquip" || fields[3].Number != 1 {
				return nil, fmt.Errorf("invalid ember equipment marker")
			}
			k.Equipment = true
		}
		for _, d := range keytable.field(record.Index, "disable state").Cells {
			k.DisableStates = append(k.DisableStates, d.Text)
		}
		if k.Object == 0 || k.HotKey != 106 || k.KeyType != "defiance grace" || k.EnableWhen != "enable" || k.EnableState != "all" || len(k.DisableStates) != 2 {
			return nil, fmt.Errorf("invalid ember key source")
		}
		r.Keys = append(r.Keys, k)
	}
	for _, v := range []struct {
		id   uint32
		kind string
	}{{r.Booster, "[booster]"}, {r.Currency, "[waste]"}} {
		s, e := emberRaw567(dir, fmt.Sprint(v.id), fmt.Sprintf("stackable/10424001/%d.stk", v.id))
		if e != nil {
			return nil, e
		}
		ok := false
		for i, x := range s.Cells {
			if x.Text == "[stackable type]" && i+1 < len(s.Cells) && s.Cells[i+1].Text == v.kind {
				ok = true
			}
		}
		if !ok {
			return nil, fmt.Errorf("ember award kind mismatch %d", v.id)
		}
	}
	if len(r.Stages) != 12 || len(r.Cards) != 85 {
		return nil, fmt.Errorf("ember incomplete resource count %d/%d", len(r.Stages), len(r.Cards))
	}
	return r, nil
}
func (r *EmberRules567) RollRoute() EmberRoute567 {
	var total uint64
	for _, v := range r.Routes {
		total += uint64(v.Weight)
	}
	if total == 0 {
		return EmberRoute567{}
	}
	n := rand.Uint64N(total)
	for _, v := range r.Routes {
		if n < uint64(v.Weight) {
			v.Dungeons = append([]uint32(nil), v.Dungeons...)
			return v
		}
		n -= uint64(v.Weight)
	}
	return EmberRoute567{}
}
func (r *EmberRules567) RollCards(selected, avoid []uint32) ([3]uint32, error) {
	var out [3]uint32
	count := map[uint32]uint32{}
	excluded := map[uint32]bool{}
	for _, x := range selected {
		count[x]++
	}
	for _, x := range avoid {
		excluded[x] = true
	}
	for i := range out {
		var total uint64
		for id, c := range r.Cards {
			if !excluded[id] && count[id] < c.Duplicate {
				total += uint64(r.Weights[c.Grade])
			}
		}
		if total == 0 {
			return out, fmt.Errorf("no eligible native card")
		}
		n := rand.Uint64N(total)
		for id, c := range r.Cards {
			if excluded[id] || count[id] >= c.Duplicate {
				continue
			}
			wt := uint64(r.Weights[c.Grade])
			if n < wt {
				out[i] = id
				excluded[id] = true
				break
			}
			n -= wt
		}
	}
	return out, nil
}

// EnabledDungeonKeys returns only native key records awarded by an actually
// selected grace card. The current client consumes its own PVF key/action data
// through the selected-card state; this does not synthesize a passive-object
// spawn, cooldown reset, damage or stat packet not verified on the server.
func (r *EmberRules567) EnabledDungeonKeys(selected []uint32) []EmberKey567 {
	var out []EmberKey567
	seen := map[uint32]bool{}
	for _, id := range selected {
		card, ok := r.Cards[id]
		if !ok || card.Key != 1 {
			continue
		}
		for _, ef := range card.Effects {
			if ef.Type == "DungeonKey" && ef.Subtype == "Passive" && ef.Key == "1" && ef.Value >= 0 && ef.Value < float64(len(r.Keys)) && float64(uint32(ef.Value)) == ef.Value && !seen[uint32(ef.Value)] {
				v := uint32(ef.Value)
				seen[v] = true
				out = append(out, r.Keys[v])
			}
		}
	}
	return out
}
