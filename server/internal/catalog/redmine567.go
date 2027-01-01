package catalog

import (
	"crypto/sha256"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const RedMine567Channel uint16 = 106
const RedMine567Content uint16 = 29
const RedMine567Source = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"

type RedMineCell567 struct {
	Tag    int
	Number int64
	Text   string
}
type RedMineRecord567 struct {
	Index, Parent int
	Name          string
	Cells         []RedMineCell567
}
type RedMineRoute567 struct {
	Dungeon, Bag     uint32
	Gimmick, Fortune []RedMineCell567
}
type RedMineRules567 struct {
	Recruit, Wait                                                                                                ConquestArea
	Level, Counter, Group, Fatigue, WeeklyEntry, WeeklyReward, Seconds, Coins, ReviveSeconds, MaxClaims, MaxBind uint32
	Fame, BindChance                                                                                             [3]uint32
	Presets                                                                                                      [10][3][4]RedMineRoute567
	Dungeons                                                                                                     map[uint32]Dungeon
	Exits                                                                                                        map[uint32]map[ConquestWarp]bool
	RewardDefinitions                                                                                            map[uint32]Script
	BindDefinitions                                                                                              map[uint32]Script
	BindRules                                                                                                    []RedMineRecord567
}

func redMineReadTable567(dir, n string) ([]RedMineRecord567, error) {
	b, e := os.ReadFile(filepath.Join(dir, n+".json"))
	if e != nil {
		return nil, e
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != redMine567Hashes[n+".json"] {
		return nil, fmt.Errorf("red mine table mismatch %s", n)
	}
	var t struct{ Records []RedMineRecord567 }
	e = json.Unmarshal(b, &t)
	return t.Records, e
}
func redMineChild567(t []RedMineRecord567, p int, n string) []RedMineRecord567 {
	var out []RedMineRecord567
	for _, v := range t {
		if v.Parent == p && v.Name == "["+n+"]" {
			out = append(out, v)
		}
	}
	return out
}
func redMineCells567(t []RedMineRecord567, p int, n string) []RedMineCell567 {
	v := redMineChild567(t, p, n)
	if len(v) != 1 {
		return nil
	}
	return v[0].Cells
}
func redMineNum567(t []RedMineRecord567, p int, n string) uint32 {
	v := redMineCells567(t, p, n)
	if len(v) != 1 || v[0].Tag != 4 || v[0].Number < 0 {
		return 0
	}
	return uint32(v[0].Number)
}
func redMineTier567(t []RedMineRecord567, p int) int {
	v := redMineCells567(t, p, "difficulty")
	if len(v) != 1 {
		return -1
	}
	switch v[0].Text {
	case "easy":
		return 0
	case "medium":
		return 1
	case "hard":
		return 2
	}
	return -1
}

// Thursday 06:00 China time; DateOnly's absolute day number aligns with the source rotation.
func RedMineWeek567(now time.Time) (int64, int) {
	local := now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC).Unix()/86400 + 719162
	day -= int64((int(local.Weekday()) + 3) % 7)
	return day, int((day / 7) % 10)
}
func redMineRaw567(dir, name, path string) (Script, error) {
	hash, ok := redMine567Hashes[name+".json"]
	if !ok || dir == "" {
		return Script{}, fmt.Errorf("unverified red mine source %s", name)
	}
	b, e := os.ReadFile(filepath.Join(dir, name+".json"))
	if e != nil {
		return Script{}, e
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != hash {
		return Script{}, fmt.Errorf("red mine source hash mismatch %s", name)
	}
	var rows []struct {
		Kind byte
		Bits int32
		Text string
	}
	if e = json.Unmarshal(b, &rows); e != nil {
		return Script{}, e
	}
	s := Script{Path: path}
	hh := sha256.New()
	var row [5]byte
	for _, v := range rows {
		c := pvf.Token{Type: v.Kind, Value: v.Bits, Text: v.Text}
		if c.Type == 8 {
			c.Reference = v.Text
			c.Text = ""
		}
		s.Cells = append(s.Cells, c)
		row[0] = v.Kind
		binary.LittleEndian.PutUint32(row[1:], uint32(v.Bits))
		hh.Write(row[:])
	}
	s.SHA256 = hex.EncodeToString(hh.Sum(nil))
	return s, nil
}

func ImportRedMine567(a *pvf.Archive, dir string) (*RedMineRules567, error) {
	if a == nil || a.Snapshot().Checksum != RedMine567Source {
		return nil, fmt.Errorf("red mine exact source required")
	}
	idx, e := loadRaidStartIndex(a)
	if e != nil {
		return nil, e
	}
	t, e := redMineReadTable567(dir, "bleedingmine")
	if e != nil {
		return nil, e
	}
	rw, e := redMineReadTable567(dir, "bleedingminerewardscript")
	if e != nil {
		return nil, e
	}
	ui, e := redMineReadTable567(dir, "bleedingmineuiscript")
	if e != nil {
		return nil, e
	}
	if _, e = redMineReadTable567(dir, "bleedingmineclientscript"); e != nil {
		return nil, e
	}
	r := &RedMineRules567{Dungeons: map[uint32]Dungeon{}, Exits: map[uint32]map[ConquestWarp]bool{}, RewardDefinitions: map[uint32]Script{}, BindDefinitions: map[uint32]Script{}, BindRules: rw}
	area := func(n string) ConquestArea {
		v := redMineCells567(t, -1, n)
		if len(v) != 4 {
			return ConquestArea{}
		}
		return ConquestArea{Town: uint32(v[0].Number), Area: uint32(v[1].Number), X: uint16(v[2].Number), Y: uint16(v[3].Number)}
	}
	r.Recruit, r.Wait = area("recruiting area"), area("party waiting area")
	r.Level = redMineNum567(t, -1, "recommand level for client")
	r.Counter = redMineNum567(t, -1, "incount dungeon index")
	r.Group = redMineNum567(t, -1, "dungeon incount single dungeon group")
	r.Fatigue = redMineNum567(t, -1, "need fatigue")
	r.WeeklyEntry = redMineNum567(t, -1, "weekly max dungeon incount")
	r.WeeklyReward = redMineNum567(t, -1, "weekly max reward count")
	r.Seconds = redMineNum567(t, -1, "dungeon clear limit time")
	r.Coins = redMineNum567(t, -1, "coin limit")
	r.ReviveSeconds = redMineNum567(t, -1, "revival use second")
	r.MaxBind = redMineNum567(rw, -1, "max bind chance")
	r.MaxClaims = redMineNum567(ui, 1, "receive item slot count")
	if r.Recruit.Town != 218 || r.Recruit.Area != 1 || r.Wait.Town != 218 || r.Wait.Area != 2 || r.Level != 115 || r.Counter != 100003322 || r.Group != 12 || r.Fatigue != 0 || r.WeeklyEntry != 1 || r.WeeklyReward != 1 || r.Seconds != 1800 || r.Coins != 4 || r.ReviveSeconds != 20 || r.MaxBind != 5 || r.MaxClaims != 8 {
		return nil, fmt.Errorf("red mine rules mismatch %+v", r)
	}
	roots := redMineChild567(t, -1, "bleeding mine dungeon slot info")
	if len(roots) != 1 {
		return nil, fmt.Errorf("red mine slot root")
	}
	for _, tier := range redMineChild567(t, roots[0].Index, "dungeon slot info") {
		i := redMineTier567(t, tier.Index)
		if i < 0 {
			return nil, fmt.Errorf("red mine slot tier")
		}
		v := redMineChild567(t, tier.Index, "info")
		if len(v) != 4 {
			return nil, fmt.Errorf("red mine four slots")
		}
		for _, x := range v {
			f := redMineNum567(t, x.Index, "fame")
			if r.Fame[i] != 0 && r.Fame[i] != f {
				return nil, fmt.Errorf("red mine unequal tier fame")
			}
			r.Fame[i] = f
		}
	}
	if r.Fame != [3]uint32{33249, 47488, 69300} {
		return nil, fmt.Errorf("red mine fame mismatch")
	}
	bind := redMineCells567(rw, -1, "give bind chance")
	if len(bind) != 6 {
		return nil, fmt.Errorf("red mine bind chances")
	}
	for i := 0; i < 3; i++ {
		if bind[i*2].Number != int64(i) {
			return nil, fmt.Errorf("red mine bind tier")
		}
		r.BindChance[i] = uint32(bind[i*2+1].Number)
	}
	if r.BindChance != [3]uint32{1, 3, 5} {
		return nil, fmt.Errorf("red mine bind mismatch")
	}
	rewards := redMineCells567(rw, -1, "dungeon clear reward")
	if len(rewards) != 24 {
		return nil, fmt.Errorf("red mine stage reward slots")
	}
	var bags [12]uint32
	for i := 0; i < 12; i++ {
		if rewards[i*2].Number != int64(i) {
			return nil, fmt.Errorf("red mine reward sequence")
		}
		id := uint32(rewards[2*i+1].Number)
		bags[i] = id
		s, e := redMineRaw567(dir, fmt.Sprintf("%d.stk", id), fmt.Sprintf("stackable/%d.stk", id))
		if e != nil {
			return nil, e
		}
		k := section(s.Cells, "[stackable type]")
		if len(k) < 1 || k[0].Text != "[booster]" {
			return nil, fmt.Errorf("red mine reward not booster")
		}
		r.RewardDefinitions[id] = s
	}
	for _, row := range rw {
		if !strings.HasSuffix(row.Name, " list]") {
			continue
		}
		for _, v := range row.Cells {
			if v.Tag != 4 || v.Number <= 0 {
				return nil, fmt.Errorf("red mine bind item")
			}
			id := uint32(v.Number)
			s, e := redMineRaw567(dir, fmt.Sprintf("%d.stk", id), fmt.Sprintf("stackable/%d.stk", id))
			if e != nil {
				return nil, e
			}
			r.BindDefinitions[id] = s
		}
	}
	ps := redMineChild567(t, -1, "bleeding mine dungeon preset data")
	if len(ps) != 10 {
		return nil, fmt.Errorf("red mine ten presets")
	}
	seen := map[uint32]bool{}
	for _, p := range ps {
		pi := redMineNum567(t, p.Index, "index")
		if pi >= 10 || seen[pi] {
			return nil, fmt.Errorf("red mine preset id")
		}
		seen[pi] = true
		rows := redMineChild567(t, p.Index, "data")
		if len(rows) != 12 {
			return nil, fmt.Errorf("red mine route count")
		}
		for _, row := range rows {
			tier := redMineTier567(t, row.Index)
			seq := redMineNum567(t, row.Index, "sequence")
			id := redMineNum567(t, row.Index, "dungeon index")
			if tier < 0 || seq >= 4 || id < 100004314+uint32(4*tier) || id > 100004317+uint32(4*tier) || r.Presets[pi][tier][seq].Dungeon != 0 {
				return nil, fmt.Errorf("red mine rotation route mismatch")
			}
			r.Presets[pi][tier][seq] = RedMineRoute567{id, bags[tier*4+int(seq)], redMineCells567(t, row.Index, "gimmick"), redMineCells567(t, row.Index, "fortune")}
		}
	}
	for id := uint32(100004314); id <= 100004325; id++ {
		if idx.dungeons[id] == "" {
			return nil, fmt.Errorf("red mine unindexed dungeon")
		}
		ds, e := redMineRaw567(dir, fmt.Sprintf("%d.dgn", id), idx.dungeons[id])
		if e != nil {
			return nil, e
		}
		start := conquestPositions(section(ds.Cells, "[start map]"), 2)
		goal := conquestPositions(section(ds.Cells, "[boss map]"), 2)
		if len(start) != 1 || len(goal) != 1 {
			return nil, fmt.Errorf("red mine maze goal")
		}
		d := Dungeon{ID: id, Source: ds, MinimumLevel: 115, MinimumFame: r.Fame[0], Basis: int32(conquestValue(ds.Cells, "basis level")), NoFatigue: true, NoExperience: true, ExcludeGoldDrop: true, Start: start[0], Boss: goal[0]}
		grid := section(ds.Cells, "[map specification]")
		if len(grid)%4 != 0 || len(grid) == 0 {
			return nil, fmt.Errorf("red mine grid")
		}
		for i := 0; i < len(grid); i += 4 {
			v := grid[i : i+4]
			xy := conquestPositions(v[1:3], 2)
			mid := uint32(v[3].Value)
			if len(xy) != 1 || idx.maps[mid] == "" {
				return nil, fmt.Errorf("red mine unindexed map")
			}
			ms, e := redMineRaw567(dir, fmt.Sprintf("%d.map", mid), idx.maps[mid])
			if e != nil {
				return nil, e
			}
			mons, e := projectMonsters(ms, d.Basis)
			if e != nil {
				return nil, e
			}
			room := Room{ID: mid, X: xy[0][0], Y: xy[0][1], Source: ms, Monsters: mons}
			if xy[0] == d.Boss {
				d.ClearMap = mid
				for _, m := range mons {
					if m.Rank == 3 {
						room.BossFocusRows = append(room.BossFocusRows, m.Row)
					}
				}
			}
			d.Rooms = append(d.Rooms, room)
		}
		if d.ClearMap == 0 {
			return nil, fmt.Errorf("red mine no boss map")
		}
		size := section(ds.Cells, "[size]")
		if len(size) != 2 {
			return nil, fmt.Errorf("red mine maze size")
		}
		greed := strings.Fields(conquestText(ds.Cells, "greed"))
		for i, v := range greed {
			for len(v) < int(size[0].Value)*2 {
				v += "A"
			}
			greed[i] = v
		}
		exits, e := conquestExits(d, nil, strings.Join(greed, "\n"))
		if e != nil {
			return nil, e
		}
		r.Dungeons[id] = d
		r.Exits[id] = exits
	}
	return r, nil
}

var redMine567Hashes = map[string]string{
	"100004314.dgn.json":            "a1c61fc019a6a111030f67b7f0a6c06383a880a2770ffd631feba886bbca20b1",
	"100004315.dgn.json":            "f7705ffc2152cf5cf1bb833790c26493b2781084c34456d68bc003d4852ed734",
	"100004316.dgn.json":            "6a5d890a3e0f2f8f579e7b949a5b3f27ae4c0fde378376e0e2dd3c1128342458",
	"100004317.dgn.json":            "a1faad05c20cc75f294272588ae1f4f6c897f9fcee9dadac6cf8b2d05693b5ea",
	"100004318.dgn.json":            "b07c2bef319bb8febedc3de635ae11486e61d9d7b03de01ad9cca2169b2623b0",
	"100004319.dgn.json":            "56c3c71e57127651ff71ba36896d1ad4a2b593acc702828ebd565fece71972ea",
	"100004320.dgn.json":            "b63655cd2c9f89da1dda9efb8ee931ed77e6b906b163f8c370e5f594ad79780d",
	"100004321.dgn.json":            "9c2d33ae733c3bdcba6fcae404d93b3bd680593f673ad83ba3427489747542df",
	"100004322.dgn.json":            "6754cd00e87cfaddee37a96d0a60d09475e32a9dd4978480b6fb6cd35df6b9fe",
	"100004323.dgn.json":            "09d4f79b510079c15e2dabf0d71d31739878cabfd1d67e6628407a922b9a64b4",
	"100004324.dgn.json":            "e9670909d1cf9ca0fb4f4eceef720197248d792947124675503e85845330972e",
	"100004325.dgn.json":            "4f1b9864b52185e840dde09a327a8c90e88ac4504bdd79dcbcd71c2753e3d2f6",
	"100004326.dgn.json":            "477b6d5c3480e796544148e548c59eea36d93c9d83540a362e084eee60b5abe7",
	"100013963.map.json":            "4d80b815a1339c1b4c54936048e516c2b59b103e6c39186ede7c1516a32dbe46",
	"100013964.map.json":            "b289e3a314e81d35115bc1e64553fc6506495334156e2a8efaae23209cccc270",
	"100013965.map.json":            "382a37191b4ccfead7d522fe0d5f9398237746d593df9b9901a819187872fdfc",
	"100013966.map.json":            "677664845dd8df229bf9f778539f8a875611e718b61d950bc2e324a918cbeab5",
	"100013967.map.json":            "ba376203778887dfbe7442c9c1f27350ab8fdcf77d8ac1c33ac89725e4d46c41",
	"100013968.map.json":            "608c06fe3f29ce604d5d53429e3cef371bf50846ea95540f5f323e172659fbaa",
	"100013969.map.json":            "1f0e20c29ccb5d054d79375619bbe9bfae0bd557634894ad4c5d66c28511b63f",
	"100013970.map.json":            "9330c3305f2fd5b53d28b5c4099abff3df0e88690d043bc77705ec4648437683",
	"100013971.map.json":            "ae18a1f4aa7e78fd23543dfe78016883cb3f91ad07c2c401233f5ca6009d8e0f",
	"100013972.map.json":            "63841961ae63ef56922406ac8518e6142c857405584ded44ff4c7e30eed199da",
	"100013973.map.json":            "ae46266b993c6a99a1b7f37470ab9e7cafeb90d23a348861571a34af0d7a0df6",
	"100013974.map.json":            "e696b4f95063d1023b18db24d997dd8e45e61e8f7ab31dcb409e7eb479639f02",
	"100013975.map.json":            "0ff5c3d7ac52d18a47a34e9399a7f04357864c0ca879cc75b8d415e41b606649",
	"100013976.map.json":            "47968156510e1552af2c7e3c4f32b0784cdf33a6b3321f8c60f56faa7f745e2e",
	"100013977.map.json":            "9c8a2003c04eb8cc5204dc2ad5677ddd58c7e253c700af53f5831c676895b7da",
	"100013978.map.json":            "8901982581a98cd4bad7c426f7c3c62ab853f258b1462f15263e0fa40c832bb7",
	"100013979.map.json":            "084befafbbc50ac4054eebc31fba6d3235efa5d7721aa40a65862cd68882fcff",
	"100013980.map.json":            "07ab9e181efaeeb3026074717cea8cbe1b135aad4990212afd8de34431d09457",
	"100013981.map.json":            "e9b676ae661865e1a004bea7c42d8f3f368d4de79bb456dda98fd7ca3af8a49a",
	"100013982.map.json":            "b2d06705d31df6e0864b466e89648e2af67185668e8f2bfb13769d358570d9f4",
	"100013983.map.json":            "2a1aaf51e7321d32f7159894eb9c377b5dc754d29f0bcc3ba68590abea9676c5",
	"100013984.map.json":            "b4dd0193beeaa575cc3d5e8a1aa34fb8559409423866665631983d3c61fa6886",
	"100013985.map.json":            "2146d8d6f5fcd74539ff700161b56b653b3b8574511a89729cd42820912dd79b",
	"100013986.map.json":            "5543560d826ec6c619229f50d48ae491e8f74276332b1e3202a7014137e39590",
	"100013987.map.json":            "6e1dac8668b43fee3cf239fb5a95d425bd7aa0d770aaee280cf4500b562a3991",
	"100013988.map.json":            "43ac37d2fcb429b29d70da3c40c444f3d10d0a33a1e227277becb75a09240613",
	"100013989.map.json":            "d47b46c825f139a043d911189dd16951f8aa2dd52233f6e93a10fdf37df07e31",
	"100013990.map.json":            "a55dcc718f36a85f9ec5a2c6505265e56a871be9f880f62251c7dec3e53981b1",
	"10406427.stk.json":             "cba62d2e3d7ea458b9a187252fb9b798050d868ab8f19a014782cc76a7f0bcaf",
	"10406428.stk.json":             "94647c7dec819558bf9c4eb4a6b4b9aadae0c90adc9a273b0c3908afc44bbc6d",
	"10406429.stk.json":             "5fa3e29e2e06ef625fc3dee9eaae6538e7df16373cfd0c0c66aa78ae0e05f830",
	"10406710.stk.json":             "e8c7d9c9738d13b1572bf5a4fe492969a68123c611ad5e89016ad8603a241029",
	"10406711.stk.json":             "160432d41be7ac35468daaca86540a86e091f5eb861f37eeab0effa21db27241",
	"10406712.stk.json":             "09de82541d7f3ca112dcf6ba8f94dcb8c9bce3936a52e23202aa7f807400f21f",
	"10406713.stk.json":             "604c7fece01299250af42430b0974922ebed214a1b1adcd18c2095a53463a1f1",
	"10406714.stk.json":             "7f32b6db59a0a8b5b3aebf8a44dae74196d637e11e8a79a625266ecafc422442",
	"10406715.stk.json":             "b5ad6fa60a71a1bd1d85cccc2dd5ef53d998307db297c7569a3f7523684059fd",
	"10406716.stk.json":             "66e132fa5ad5614c960d0b671d2bd68c89f393ff9a2578cd9b6fc21787bfc694",
	"10406717.stk.json":             "c3bc1c3ca8fc71b9d4af99f9f3952ebb6c40ade5ea4315ce9e77e8dfafde8570",
	"10406718.stk.json":             "4921e8351fb1cdb8df670fa244d73cf059157d80f7bebc2648acbf8386d74d41",
	"10406719.stk.json":             "b974f4c745fe14a89e66745f20adc9f524fe6a60317ef93799b8f3736620cc13",
	"10406720.stk.json":             "6b8e48a622deb93c51a8448fe5437fd4329fb3a6a686aa5254c9be0c8940eed4",
	"10406721.stk.json":             "7737dbc53318a97f36ee7d59db3f8cfb1482f52a699c412598e9dc66d5b228a6",
	"10406722.stk.json":             "5fc5062987df0553b2f20ba07862346c910a90945a0d4fe85ee43d15adb2e57e",
	"10406723.stk.json":             "ed2d2e36d57afaf5fa5af9f04391417e8f76170c6b338c3594f33244bf9c6e7c",
	"10406724.stk.json":             "23d85eddb04d44f5900fa1f6901a224a78a32446f9cdd0af1c1e2b1c2555170b",
	"10406725.stk.json":             "4042b060fbe2d5f7a7f36e6214c19cad25945a5bc79125f37ff9e40873a17d26",
	"10406726.stk.json":             "0c3b3f8a30009f7d9d4cd3d1644a1a217f70dbcee27258b90d6228edd4045f9a",
	"10406727.stk.json":             "f4760982ff1c8326ed6ac98acd6b1e2b0aac3b7e41e660b4a9d9788a94e4b206",
	"10406728.stk.json":             "4d6cd0affec483e6116dea110c07c31b1b504a6fcd072107175b6c3cfa58023f",
	"10406729.stk.json":             "47d537abb9e1d49433bac47e326f54c9a129c77c337587aa8202abb229127349",
	"10406730.stk.json":             "0181616033c995b90d2d96bdf31d0ce128d4d402185b6a8c78dbe8def2da934a",
	"10406731.stk.json":             "481b345952c014c046cc9ac0be2b5b7ae04398126be7fd4cb93317327322a02d",
	"10406732.stk.json":             "baf2f99f8031d303e5bb9af5c32859c69fd4ff65ecb43df934cace0df483f71d",
	"10406733.stk.json":             "8515fec586143587e4762397146cfa7b045e6e8943bde1896e0d907b03c9b896",
	"10406734.stk.json":             "24dfa2332619753688ef90dcb02a063114e4602c64123b4674e4392eef89e990",
	"10406735.stk.json":             "4472102f39e6d1cd52afb8eafda2dff51f9b3979abba9a447a03b33c699454b9",
	"10406736.stk.json":             "cc192ccd8820e50d8bc939b419ac2ffd0893c11f301b15dfc73fcbc5c0fa19a6",
	"10406737.stk.json":             "f5abd0d23fc81e81afbd9635862c7c5b39795f3657fd30237c711616a2e384a6",
	"10406738.stk.json":             "f7ee4a53ae01404a53ed08e1f67a4895bb57a62a1d4daad4c496a92999917637",
	"10406739.stk.json":             "8c836335f57e5aee3a65b7694ca2a54ce15823fc4443824853ebcb4ff096de1a",
	"10406740.stk.json":             "f2925155818811acc6153f05efa907eb0f710ae41254662d56bf1680efd76f09",
	"10406741.stk.json":             "05e41a5ba85450ebbdd84d736d5e1b0f6444ec7cbb21bbd2048f2aeb8a28d350",
	"10406742.stk.json":             "4303480ec50734aab2c4ba9896c36d2d62bfda6484160ca5227eae60e4c2dcb5",
	"10406743.stk.json":             "5f2f7e8c61ed741937c0f55d891cf954fffdfd6d5d6da56abed0755ff0d2c352",
	"10406744.stk.json":             "9890fe90ebb351095839b9dea42bd578ad4a999dd0513e6a75aeee8b5bda1467",
	"10406745.stk.json":             "df6993b4d2914cd9a7c9d6b60da337e61954bb55b86be275d6527f86327ae743",
	"10406746.stk.json":             "41649288d8e49d10a754008c95d38cf6545201c22d8ec5b0200a5f1863f47bae",
	"10406747.stk.json":             "d7815e7279cf113db9890e7366892ba6fd010f991d693114fdb65daf48cba384",
	"10406748.stk.json":             "d2767833b39e6fa47f1442ede97575c223abf2b669e29d57d13646f07419d5c3",
	"10406749.stk.json":             "66429c6f882f3463b616ca813570f7a16a94342322c5c48e0c5f2a6736f1680b",
	"10406750.stk.json":             "320a5eda9470799dcbe2d4820f42834f23bcabe24391fda4c478874033ccdcea",
	"10406751.stk.json":             "6aa64d90492782328416fbe08f745549ac71ebeaff3b81ced77286a1454d0e76",
	"10406752.stk.json":             "3dcc690796dff08386013745aba983bcbbce0b42fe0808c7b3705e4c70f6c7e5",
	"10407160.stk.json":             "8059394f90a741b6178f402201b5217e8642fbd81f0e4fad4995edba800c7516",
	"10407161.stk.json":             "de763dd5edacc3745a4d3f8cf02d82895f19982c79a48781f7a61f7d69ecbdeb",
	"10407162.stk.json":             "07a52973c17966de83f4e35eae1a64cd972f79f69bbd1c962c3d820df7d99a0a",
	"10407163.stk.json":             "fc3f5cd375c6ffe9ee602d4538d2478defd6ae34164756afdf51e9882f8de5aa",
	"10407164.stk.json":             "0db480759c254f09dd11ae37a2f740251584f61b3021504833403f20a7dae1b0",
	"10407165.stk.json":             "fe4b98a50cf2c03a9f380e33def1c487c14a050b44b1aec6a79bc079348c45ac",
	"10407166.stk.json":             "b7d21b0d5d9eb77383cc719b4f1087e5644252a30c04be035daee57a5bb5251e",
	"10407167.stk.json":             "878dd5e087241ca3e6b05e89d341322a24e76bac193491cf04ed4ccd7001ac3f",
	"10407168.stk.json":             "1e83ad7ba1f74f8a73cbe619381212293f4e890ef30dbda525d384c426556582",
	"10407169.stk.json":             "4a2a18327e5517b21c9ab78055f42effc37de638831025757f943771783a6682",
	"10407170.stk.json":             "7d3d7770b41ea43acb90cfe3d1dfbc750151b23a1f90fd6588c748d7df7e6142",
	"10407171.stk.json":             "e55264fc9d26e192982b36adb57aa0f53a035813761841858d4e2a66dbe7ec6b",
	"10407390.stk.json":             "d13f0e5e2c6f66cf7657cb0e9a90ad39f13601fe120ab354c507eef9afe5203b",
	"10407391.stk.json":             "915a915b0eadb75f6bbc3ec78f1e4cee5bcc9ee47cd43fe479d6d0c2134e4222",
	"10407392.stk.json":             "58450946b4e2690df474aa39e1781b256938c8776ea5b1c9bd7c2ebd4d1adc46",
	"10407393.stk.json":             "bdc075f010e99af7e1ffbe868bbe1169862367a139e31effa7b8cc334ba3f466",
	"10407394.stk.json":             "c19d6ff81aeb89b7d14c7050a8216004e17015921d845481823949c2c05e9c3e",
	"10407395.stk.json":             "3854727a2695e453b79a11a1d62119d671ebeb6073f29e71af82e7471dd9f98e",
	"10407396.stk.json":             "d2f8c48cca92e98901ba0af50625b4d2d86ceff46ccc06cd4a26c496434eb0e3",
	"10407397.stk.json":             "b158ae632a1bb90a830667568ba829e9041bc3bb9d54fd80f4399200174afd48",
	"10407398.stk.json":             "e154c1afde0f39a0d880e2035eec5c7e8005d32edeeb2fdf8712c54f17e2621c",
	"10407399.stk.json":             "56fd7261ba94e05cf29a1c34d975ebae6a2374678cadde856731f2e2d90fc5d9",
	"10407400.stk.json":             "7127817759675bc4be7b205b705ef9d0694f0ad1908564095f886a1fa2d6b5bb",
	"10407401.stk.json":             "bf1877b7a50d7f6c4bd8c25678bd5724023d0beadbb3d385fcbc9fae0ad79004",
	"bleedingmine.json":             "e8cdb10bf2878d3621ca064d7f31141323d87cbd75b5c0ba299c3ae915513e04",
	"bleedingmineclientscript.json": "e71243054fd0342bdc545aa03ba953b47666c0008d79e626be47a1d6bb93e12b",
	"bleedingminerewardscript.json": "b7c263dd714a55a06a286ce162c69ed6ac661fa7cffda0d129f253e9426c4fad",
	"bleedingmineuiscript.json":     "08aca4636c3446d23769009ac711f2200b8bb5742123e78a0e2ab14ca9a41b61",
}
