package catalog

import (
	"dnflocal/internal/pvf"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type NativeSupplementSpec567 struct{ Path, SHA256, File string }

var nativeSupplementSpec567 = []NativeSupplementSpec567{
	{"Contents/2025/WorldBossContagion/Dungeon/Map/AfflictedGrounds/100008890.map", "9e1ecc8200d5f5ce43a0f32d38ca7370119d7538d1864bd9219f76e4c9065a84", "5d7963a063ae01828c469e9f81bb1e4b04036b19f89553536b187ce13c625ed5.json"},
	{"Contents/2025/WorldBossContagion/Dungeon/Map/AfflictedGrounds/100008891.map", "4469a1cdb716a4c418ca6886f16b8f1e5bffeba5666372972e0b9af2dc167098", "d3f35d2f27c76b845bca3106367ba38f061cf3fa1952c8af03255635d7b70763.json"},
	{"Contents/2025/WorldBossContagion/Dungeon/Map/AfflictedGrounds/100015500.map", "9d4aeef279535badd582c639c14f1762efcecfd5e054998648ec253f726803a5", "40a8df2cf80b8ef89d956546490595f3b594b40fc228cd05cf313230a2476b77.json"},
	{"Contents/2025/WorldBossContagion/Dungeon/Map/BlackSepulchre/100008894.map", "f77eed0be740aea610dfda226523b8bb8b43ed2b27ee740d80368b56b7b29ee4", "57b0d88b67d19a19c8dca35cda5aca09b0e3759b61451576730cdf7549133c12.json"},
	{"Contents/2025/WorldBossContagion/Dungeon/Map/BlackSepulchre/100008895.map", "204f53da78b97bbb1138db7fd5ffd8d1d374340c54a10dd47bf6ecd2aefef781", "ca953670ce7aea9acba4cb90a8561fe35772176cba901df7d1614f5d08ecc0e1.json"},
	{"Contents/2025/WorldBossContagion/Dungeon/Map/BlackSepulchre/100015502.map", "1fb76bd18ba6011ee1c334653545211cd8168134c821b3e3cf2dafbafba2d2cf", "c22e4572d63699736ef0c60f33f4cf9cc63908496457851bd0249f572e1ec53f.json"},
	{"Contents/2025/WorldBossContagion/Dungeon/Map/GardenofDisease/100008892.map", "a21ca2bd30660d6cd0fbd9b8c8a9940aa979f1d317d03419e311d899e5d54d4b", "412d84ee3dea57f64a76bf8f24cd9f0326fb71a1448e234029eed5890d66cca2.json"},
	{"Contents/2025/WorldBossContagion/Dungeon/Map/GardenofDisease/100008893.map", "41c9cb7c949ca9572e6ce64f4f2780eaf0db4897d53475a8203fcfec052d1be5", "8ef4b601538cc656d32555045dc301a7f4378aba2227ec0f645614cadeae2dcb.json"},
	{"Contents/2025/WorldBossContagion/Dungeon/Map/GardenofDisease/100015501.map", "732ca288cf01601adbfd7e08be787bbc470c438c68e9cc1e2dcbfd9aa60520bc", "2469fb817468f37abb05ff719cfb3230f19646c578bf570fd8f3f86329fcbdca.json"},
	{"Map/Cataclysm/ChangeClass/76032_ChangeClass_S_(0,0).map", "58e3a40d1907086c3786939a2c1396b5340dbe775f416aea75486b9c3d63c6ed", "fc8b1fe2fe7a0a892b551e45e0cfdb40cac7f504521333469087417fbcb5eb12.json"},
	{"Map/PoongjinTrainingRoom/100008783_Left.map", "2fe2cd4ce9a5f0dabca13b0ba9a7a569b21ff44c2cd96322202a372442c1fa84", "9138e574931bd4806cacc39801d98d4666b4e453812b03dec2f1740a70f69192.json"},
	{"Map/PoongjinTrainingRoom/100008784_Center.map", "149a0757be959305f1083f153f90a12b8ac1ccb339eab3dd17946ea75436084e", "473668b012a8b13ddd49fbb48ea2958057121c0acc7f6c913be3dc4915f84057.json"},
	{"Map/PoongjinTrainingRoom/100008785_Right.map", "f90eed682ac986c8621bf43530d9fbc63486cba59e54840ae8e8dd96e115def6", "d600e773dcd449219e5c05c1e4065f607909fe1bb8384277170c94b6b78cfacb.json"},
	{"Map/PoongjinTrainingRoom/100010442_Left.map", "aae5cb9c75a5f313fa62324457d54e4b3f39521ec7d148826b1e616009303331", "3883769fd6a5edb3cd765c2523d84bd83418c2294ab88797338325cf73fd044a.json"},
	{"Map/PoongjinTrainingRoom/100010443_Center.map", "81363de29c2b00cc5df16341b243a79c3bb9bc31fe3724097e0f61424f2b53fc", "96838d8ba66e82e12723758a11101cd45e39c25d119086a943a2d65e54e505c2.json"},
	{"Map/PoongjinTrainingRoom/100010444_Right.map", "37b4c0a031dea9b09865f509f3b38a4d72282c394c2c2fb46dea76c644de99b6", "acb2cfb34e9af399590b7c63dc7df39dcc6482131ef3e34c421f0ca68980b000.json"},
	{"Map/PoongjinTrainingRoom/11100(0,0)start.map", "f28f4ec9c05f268842186190e822c037473a054a5cec8496373e94804e290c50", "d40603eba502727dfef258d5c57775529b986f41d52aa6e72803e02488645630.json"},
	{"contents/2023/arbitrator/dungeon/arbitrator.dgn", "44e26897ff150d46e7bc3ae31d187caedd579aa801ef8065cab2fe800aacd5ac", "39898a1eb9cf7124bf565cff766573931660f90dd36cae4b802ca81b861af281.json"},
	{"contents/2023/arbitrator/dungeon/map/100008761.map", "7607f78732094b9fc68e6210f429f1cc664e880f7888f7002f1b4f914bb1bc9e", "aa6903962540f2dad55a445fad0f8b17a99ebb2ba9b1f78b908af471e6f32de8.json"},
	{"contents/2023/arbitrator/dungeon/map/100008762.map", "43709e7ca8e99ee3ac3f6494bf0875b2a2567e7d2446667bd993b43d88965e98", "868e107c0997f41e7d7384e22afa6befd31646557863952730b981fd5ef5dec5.json"},
	{"contents/2023/arbitrator/dungeon/map/100008763.map", "84ee5cc5dd523fbe02fbad7c767672bcfc0f58f1dd17b65c00d59c598b4a63d5", "7e63f1d94f08a4886143502d927f8f14513d7c07b907028f99e66834de76fabf.json"},
	{"contents/2023/arbitrator/dungeon/map/100008764.map", "d82e957c63540fae9637c56d8c31a86456e5f596af396704b7a82d0a229be3d5", "061dc366b179fee6d12bbc718b18cb4109aded5f90f18469c2baa812aaf48f5d.json"},
	{"contents/2023/arbitrator/dungeon/map/100008765.map", "b42602ab25a8ef260c0f71f6bee4b9998c80434d901d34108ece2ac14f2c4d62", "ac85d1f41e6ccf8ba3a80d5fef78c5029b908558e52db13d7198f37a70866c16.json"},
	{"dungeon/cataclysm/changeclass/7142_changeclass.dgn", "f27d88ac23b37b97c3af48c1ad1f7d4ff473d41286347a3013fb6d3737598463", "1531f7799427bdce18035778298fbf904d486a01fbe6e1d474dce4b470dd891c.json"},
	{"dungeon/poongjintrainingroom/poongjintrainingroom.dgn", "bcd838431d29ea19fa49f86dc9ff09de6ebf51b9dd61b2b23febb2601121525b", "ef73b5ae07c312b366929028ab369fa4b3f96de4076e9762a9d0893b7b041464.json"},
	{"dungeon/poongjintrainingroom/poongjintrainingroom_eachmap.dgn", "673c7087f7c3f0ce5e2251d1fa22e60704acaa0f01c36b3997dc1dd65b975e8b", "01d582b6c15049199e58deb4e1e45044fb087afbb17cf5bb040b405182c53ddc.json"},
	{"dungeon/poongjintrainingroom/poongjintrainingroom_movedungeon.dgn", "f2ed61b4c5f0c4deea6796ac61cfa0cd7338857e5d3c3d1d079407a4f100b79b", "6098a48f5d9010e2352651a4f104ecc82d6a060240bf99805cfa7d9468cc2a9a.json"},
	{"dungeon/poongjintrainingroom/poongjintrainingroom_movedungeon_eachmap.dgn", "acfe0818e37bd49f8c4afb39307004335c49d7d1ff41f0079f7ca488466eb927", "3a930e4d81dd9965ccd4ae7ff64d9fe1eb339d3b95867995816dd6598cc75f85.json"},
	{"dungeon/poongjintrainingroom/poongjintrainingroom_movedungeon_keepstate.dgn", "fa6829f1d9583a3386f7de7bae85bf234b8f6d10d4bb507ea7b74b677d526383", "e401b49476fc47eeaeb4ff2c34f6e9d11ca754d33cb46b1f48aa927ce5181fee.json"},
	{"dungeon/poongjintrainingroom/poongjintrainingroom_movedungeon_keepstate_eachmap.dgn", "8a541befa067e9717c8169a8f18b964f87b8c4ba12d7fe0e5f8f3014917493b1", "24ff813d10317dd6bf5fc30f6d76ff80de5983bd7958cb6344ecddcbf5587942.json"},
	{"map/chn_wedding_couple_dungeon/chn_wedding_couple_01.map", "bfcf4866de61e89034643408c59d54719dd7d2a1e9ee7f243ae2046dacecd8c7", "dd7c4854193c3c560e1b24ee3a5f5df94d1fb19418e7f86210d90d683c4a3df8.json"},
}

func NativeSupplementSpecs567() []NativeSupplementSpec567 {
	out := append([]NativeSupplementSpec567(nil), nativeSupplementSpec567...)
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
func nativeSupplementSpec(path string) (NativeSupplementSpec567, bool) {
	for _, s := range nativeSupplementSpec567 {
		if strings.EqualFold(strings.ReplaceAll(path, "\\", "/"), strings.ReplaceAll(s.Path, "\\", "/")) {
			return s, true
		}
	}
	return NativeSupplementSpec567{}, false
}
func exactNativeSupplement567(a *pvf.Archive, path string) (Script, error) {
	spec, ok := nativeSupplementSpec(path)
	if !ok {
		return Script{}, fmt.Errorf("no verified local supplement for %s", path)
	}
	// Prefer the user's own local full archive or complete script cache.
	if a != nil {
		if s, e := ReadScript(a, spec.Path); e == nil && strings.EqualFold(s.SHA256, spec.SHA256) {
			raw, e := json.Marshal(s)
			if e == nil {
				return conquestSupplement(raw, spec.Path)
			}
		}
	}
	dir := os.Getenv("DNF_NATIVE_SUPPLEMENT_567_DIR")
	if dir == "" {
		return Script{}, fmt.Errorf("missing local source %s; generate supplements from your own matching PVF", spec.Path)
	}
	raw, e := os.ReadFile(filepath.Join(dir, spec.File))
	if e != nil {
		return Script{}, e
	}
	s, e := conquestSupplement(raw, spec.Path)
	if e != nil {
		return Script{}, e
	}
	if !strings.EqualFold(s.SHA256, spec.SHA256) {
		return Script{}, fmt.Errorf("local supplement digest mismatch: %s", spec.Path)
	}
	return s, nil
}
func ExportNativeSupplements567(a *pvf.Archive, out string) error {
	if a == nil || out == "" {
		return fmt.Errorf("matching local archive and output directory required")
	}
	// Verify every source before writing; never publish user data.
	type row struct {
		spec NativeSupplementSpec567
		raw  []byte
	}
	var rows []row
	for _, spec := range NativeSupplementSpecs567() {
		s, e := ReadScript(a, spec.Path)
		if e != nil {
			return fmt.Errorf("%s: %w", spec.Path, e)
		}
		if !strings.EqualFold(s.SHA256, spec.SHA256) {
			return fmt.Errorf("source digest mismatch: %s", spec.Path)
		}
		raw, e := json.Marshal(s)
		if e != nil {
			return e
		}
		if _, e = conquestSupplement(raw, spec.Path); e != nil {
			return e
		}
		rows = append(rows, row{spec, raw})
	}
	if e := os.MkdirAll(out, 0700); e != nil {
		return e
	}
	for _, row := range rows {
		f, e := os.OpenFile(filepath.Join(out, row.spec.File), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			return e
		}
		_, e = f.Write(row.raw)
		ce := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	}
	return nil
}
