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
	"slices"
	"strings"
)

const DreamTower567Channel uint16 = 100
const DreamTower567Content uint16 = 30
const DreamTower567Source = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"

type DreamTowerMilestone567 struct{ Progress, Monster, MonsterPercent, Item, Count uint32 }
type DreamTowerFloor567 struct {
	Level, Score, Seconds, CoinPenalty uint32
	Bosses                             []uint32
	Milestones                         []DreamTowerMilestone567
	Dungeon                            Dungeon
	Exits                              map[ConquestWarp]bool
}
type DreamTowerRules567 struct {
	Level, Fame, RewardItem, RewardStack uint32
	Recruit, Wait                        ConquestArea
	Floors                               []DreamTowerFloor567
}

func dreamtowerRaw567(dir, name, path string) (Script, error) {
	hash, ok := dreamtower567Hashes[name+".json"]
	if !ok || dir == "" {
		return Script{}, fmt.Errorf("unverified dream tower source %s", name)
	}
	b, e := os.ReadFile(filepath.Join(dir, name+".json"))
	if e != nil {
		return Script{}, e
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != hash {
		return Script{}, fmt.Errorf("dream tower source hash mismatch %s", name)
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
func ImportDreamTower567(a *pvf.Archive, dir string) (*DreamTowerRules567, error) {
	if a == nil || a.Snapshot().Checksum != DreamTower567Source {
		return nil, fmt.Errorf("dream tower requires exact source")
	}
	idx, e := loadRaidStartIndex(a)
	if e != nil {
		return nil, e
	}
	main, e := dreamtowerRaw567(dir, "main", "contents/2025/memoryoffeat/etc/main.cos")
	if e != nil {
		return nil, e
	}
	r := &DreamTowerRules567{Level: 115, RewardItem: 10401446}
	area := func(name string) ConquestArea {
		v := section(main.Cells, "["+name+"]")
		if len(v) != 4 {
			return ConquestArea{}
		}
		return ConquestArea{Town: uint32(v[0].Value), Area: uint32(v[1].Value), X: uint16(v[2].Value), Y: uint16(v[3].Value)}
	}
	r.Recruit, r.Wait = area("recruiting area"), area("party waiting area")
	if r.Recruit.Town != 208 || r.Wait.Town != 208 || r.Wait.Area != 1 || conquestValue(main.Cells, "need fatigue") != 0 {
		return nil, fmt.Errorf("dream tower admission source mismatch")
	}
	f, e := dreamtowerRaw567(dir, "fame", "etc/dungeonetc/antievilinfo.etc")
	if e != nil {
		return nil, e
	}
	for i, v := range f.Cells {
		if v.Text == "[channel kind]" && i+3 < len(f.Cells) && f.Cells[i+1].Value == 100 && f.Cells[i+2].Text == "[channel enter min fame]" {
			r.Fame = uint32(f.Cells[i+3].Value)
		}
	}
	if r.Fame != 33992 {
		return nil, fmt.Errorf("dream tower fame mismatch")
	}
	reward, e := dreamtowerRaw567(dir, "10401446", "stackable/10401001/10401446.stk")
	if e != nil {
		return nil, e
	}
	kind := section(reward.Cells, "[stackable type]")
	if len(kind) == 0 || kind[0].Text != "[material]" {
		return nil, fmt.Errorf("dream tower reward definition mismatch %v", kind)
	}
	var ok bool
	r.RewardStack, ok = resolveSourceStackLimit(section(reward.Cells, "[stack limit]"))
	if !ok {
		return nil, fmt.Errorf("dream tower invalid reward stack limit")
	}
	limits := section(main.Cells, "[limit info]")
	if len(limits) != 20 {
		return nil, fmt.Errorf("dream tower timing count")
	}
	infos, e := textBlocks(main.Cells, "info")
	if e != nil {
		return nil, e
	}
	for _, info := range infos {
		level := conquestValue(info, "level")
		if level < 1 || level > 10 {
			continue
		}
		id := conquestValue(info, "dungeon index")
		if id != 100004195+level || idx.dungeons[id] == "" {
			return nil, fmt.Errorf("dream tower unindexed floor %d", id)
		}
		fl := DreamTowerFloor567{Level: level, Score: conquestValue(info, "score"), Seconds: uint32(limits[(level-1)*2].Value), CoinPenalty: uint32(limits[(level-1)*2+1].Value)}
		for _, x := range section(info, "[boss monster index]") {
			if x.Type != 0 || idx.monsters[uint32(x.Value)] == "" {
				return nil, fmt.Errorf("dream tower boss not indexed")
			}
			fl.Bosses = append(fl.Bosses, uint32(x.Value))
		}
		if len(fl.Bosses) == 0 {
			return nil, fmt.Errorf("missing dream tower bosses")
		}
		rows := section(info, "[rewards]")
		if len(rows) != 50 {
			return nil, fmt.Errorf("dream tower milestone count")
		}
		var total uint32
		for i := 0; i < len(rows); i += 5 {
			v := rows[i : i+5]
			m := DreamTowerMilestone567{uint32(v[0].Value), uint32(v[1].Value), uint32(v[2].Value), uint32(v[3].Value), uint32(v[4].Value)}
			if m.Item != r.RewardItem || !slices.Contains(fl.Bosses, m.Monster) || m.Progress != uint32((i/5+1)*10) {
				return nil, fmt.Errorf("dream tower reward mismatch")
			}
			total += m.Count
			fl.Milestones = append(fl.Milestones, m)
		}
		if total != 100 || fl.Score != level*1000000 || fl.CoinPenalty != 20 || fl.Seconds != 240 && fl.Seconds != 360 {
			return nil, fmt.Errorf("dream tower floor rule mismatch")
		}
		ds, e := dreamtowerRaw567(dir, fmt.Sprintf("%d.dgn", id), idx.dungeons[id])
		if e != nil {
			return nil, e
		}
		if conquestValue(ds.Cells, "minimum required level") != 115 || conquestValue(ds.Cells, "basis level") != 145 {
			return nil, fmt.Errorf("dream tower floor level mismatch")
		}
		start := conquestPositions(section(ds.Cells, "[start map]"), 2)
		goal := conquestPositions(section(ds.Cells, "[boss map]"), 2)
		if len(start) != 1 || len(goal) != 1 {
			return nil, fmt.Errorf("dream tower maze goal")
		}
		d := Dungeon{ID: id, Source: ds, MinimumLevel: 115, MinimumFame: r.Fame, Basis: 145, NoFatigue: true, NoExperience: true, ExcludeGoldDrop: true, Start: start[0], Boss: goal[0]}
		grid := section(ds.Cells, "[map specification]")
		if len(grid)%4 != 0 || len(grid) == 0 {
			return nil, fmt.Errorf("dream tower room grid")
		}
		found := map[uint32]bool{}
		for i := 0; i < len(grid); i += 4 {
			v := grid[i : i+4]
			xy := conquestPositions(v[1:3], 2)
			mid := uint32(v[3].Value)
			if len(xy) != 1 || idx.maps[mid] == "" {
				return nil, fmt.Errorf("dream tower unindexed room")
			}
			ms, e := dreamtowerRaw567(dir, fmt.Sprintf("%d.map", mid), idx.maps[mid])
			if e != nil {
				return nil, e
			}
			mons, e := projectMonsters(ms, 145)
			if e != nil {
				return nil, e
			}
			room := Room{ID: mid, X: xy[0][0], Y: xy[0][1], Source: ms, Monsters: mons}
			for _, m := range mons {
				if slices.Contains(fl.Bosses, m.Template) {
					found[m.Template] = true
					room.BossFocusRows = append(room.BossFocusRows, m.Row)
					if m.Template == fl.Bosses[len(fl.Bosses)-1] {
						d.ClearMap = mid
					}
				}
			}
			d.Rooms = append(d.Rooms, room)
		}
		if len(found) != len(fl.Bosses) || d.ClearMap == 0 {
			return nil, fmt.Errorf("dream tower source targets absent")
		}
		size := section(ds.Cells, "[size]")
		if len(size) != 2 {
			return nil, fmt.Errorf("dream tower invalid maze size")
		}
		greed := strings.Fields(conquestText(ds.Cells, "greed"))
		for i, v := range greed {
			for len(v) < int(size[0].Value)*2 {
				v += "A"
			}
			greed[i] = v
		}
		fl.Exits, e = conquestExits(d, nil, strings.Join(greed, "\n"))
		if e != nil {
			return nil, e
		}
		fl.Dungeon = d
		r.Floors = append(r.Floors, fl)
	}
	if len(r.Floors) != 10 {
		return nil, fmt.Errorf("dream tower 10 floors not found %d", len(r.Floors))
	}
	return r, nil
}

var dreamtower567Hashes = map[string]string{
	"100004196.dgn.json": "6c7d18c1f5a2295f574434871f7dc2a2bcc352089a1fa503f0ec1e6d89b82411",
	"100004197.dgn.json": "940d7bf22023be1b5d793ad979bf078c1b514a5062da5bd0d1af40b4b63e5e70",
	"100004198.dgn.json": "fd9d43fa67cd9bbfd5b08c93e6167e34fe6198199ba68169638b9358b80c0ac4",
	"100004199.dgn.json": "b949d796ce03278721a9b4b8d20d3a7abdb6b6b3aafa0052e384535533632317",
	"100004200.dgn.json": "b5d63a4391ef2ec393dfc9170e8c880cc228af5f998c808ddeceb11bd7ece2b2",
	"100004201.dgn.json": "6bc598b1c8cd9fae6e3f190b08472e893f7aef14644715f28f7c214590bb5c0d",
	"100004202.dgn.json": "00da51695b560ffbe3bb4394c63bc1dad23eb2d7e97f7c0ddf1fe1336e5bd2d5",
	"100004203.dgn.json": "bc232600822962e8a9c843019e1ff797461df97ba07e4300f410083557f7d2ed",
	"100004204.dgn.json": "6dd25ec76500fd4eb68880672d7c449e44a256482b384911689010f5fad1afc8",
	"100004205.dgn.json": "8655a936c96a45f46d96d120f4a61a8f28590a956d9d85bcf5fd552f4ffbbdbe",
	"100010122.map.json": "ce459531f02816335cd1a620708fa6e4f50cfcecdca6607267594c4d8e8a6b6d",
	"100013788.map.json": "1a5775bfc2aae64a3eec6f3d308c6b33c40ca091644afff68d7482adfce7bd53",
	"100013789.map.json": "abf36b03f135682fc84fa25ea3162f4875543a9c945f78cfce596744403edf5c",
	"100013790.map.json": "974134958954e9e7aaa3c97bce13277b9ea79ca4fc7f0fa240b0fd3aef452aaf",
	"100013791.map.json": "d18f3b2a00091147b938fceb52f68d7f62b01d3bdf418d6abd04574696a6ae27",
	"100013792.map.json": "ecddad698a7acbca7c2cd7f44c50dd927da0a50db00a920f3f368f50ff025ad3",
	"100013793.map.json": "ae6a8f8d6fb17b14e3561f49c91ae4cef51647dbace74ef4fc47c8196868c4f5",
	"100013794.map.json": "8bc9699a4eb481ec025d038ca23c72aad3b1c7824a35eafcf46911d9c22bd120",
	"100013795.map.json": "d81934576bf528071194673a0faacdd9c15a704ad1c590c46ffaee439d5989e5",
	"100013796.map.json": "cc0d13193cf5f2a1d981b07adfdd6f49fc492be4e698b1d10d38fe353fde439c",
	"100013797.map.json": "c6b9e341bf37b43a72b860bad87102d07fd5ee03a020ccd38d1a38cfbe24f9b8",
	"100013799.map.json": "be6c11f264245c93ec1150cf953233356a0cd53ddf7df301fc8b9206994aea4d",
	"100013800.map.json": "2c2a3d4e2bd5f2989a025c5bd283ae8dbdbbc3150e0719754d927df7c5ebd634",
	"100013801.map.json": "a745f9f2a9245037d949041f108220e585ac0eb155c4857043685ae444258d2f",
	"100013802.map.json": "4e9a3a54f6aef2a225d5755c508a6a7a3c39c7fa1aba1bff050559ab41e3f728",
	"100013803.map.json": "f7cf6e3d2c74737c523cd756ac09abe04783599b864e139edd2888de15502b22",
	"100013804.map.json": "578e3935f953742757e8184a86095bf116268a7faaf50f35546831172d4eff5f",
	"100013806.map.json": "61f352560c6cc7f1e204bd2941585f4da20669284274bd6a28394f43fefc424a",
	"100013807.map.json": "8f171d09520f6766ebef776b14a997bfc45b12aacdcd9581efdad999c6f64dc0",
	"100013809.map.json": "f0e713a96eb5025268213ef747e19944cabab5a9b35abf10bbf792e335369ef7",
	"100013810.map.json": "f6db712fa1f1a838830f7a5394a70b377a12fbb1b8f4c6ad540d14bb88da1ac2",
	"100013811.map.json": "ef7ee672912e6d913c78994a3c2309c5a3f80c68c3f1b3489c7a84da2a827e10",
	"100013812.map.json": "d9f45ddbb9bd5b4beec6da6daaa36db5029bc5f3fa8a24d9cb2f4066cc2df41a",
	"100013813.map.json": "a92cc7dcd98f0eaa8f4b750f36cccecb6a931f744ef7f04bc7de69b9d16b1cc3",
	"100013814.map.json": "1c04cfbcd4336d705e48c9c265f5dac3f246ddfdc65b24bffffbfc59769a2fba",
	"100013815.map.json": "8699dfa1c11648ebb02d3e743e827e5dd32997b6be5da0ad32f23381d186a137",
	"100013828.map.json": "e4be79da685f3d0ee90a13f01c631a6c47578812f4b7e9a6afe8e74057dc18c3",
	"100013829.map.json": "ab282f05a12e92a3603141a4d1b4ffda3433b375c13b1b6366abab41c514da9a",
	"100013830.map.json": "1a0bf59cb48d2e19e9c207a8cc8a300860bb12faa840176a14d187251a2ec964",
	"100013832.map.json": "f8d47425b6f0ae34d434be2537ae28fd4bc0131d7f137922e44c7b21f9558a6f",
	"100013835.map.json": "68ffcc973974529268a9f536e6d76c034ee189b4119e3090170f9d3b4ac4820b",
	"100014144.map.json": "6a444f370c73bfac1af4aee29dea772b27fdee502b768da1c9576def35ca24d3",
	"10401446.json":      "702bb112c4c6814dd1bb833cbd181090765f1d3b5bf28d5f6763c6b66503380e",
	"fame.json":          "f873b2e83072489f3cc2052be4e22b146abf5250b1cfc1ba73bebb9fd03eb572",
	"main.json":          "347a39ee6a39d7c4f5ba551410d9abe645da6ccc4e658d36f30fe87f2d869662",
}
