// catalog560 regenerates independent 56.0.21.0 catalogs from its own PVF.
// It never reads or changes the live character DB or the old catalogs.
package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	permanent := flag.Bool("permanent-items", false, "exclude item deadlines from generated catalogs")
	source := flag.String("pvf", "../data/client-560/Script.inner.pvf", "new decoded PVF")
	cache := flag.String("script-cache", "", "read a merged SQLite script catalog instead of a PVF")
	output := flag.String("out", "../data/client-560/catalog", "independent staging output")
	tutorialOnly := flag.Bool("tutorial-only", false, "regenerate starter, tutorial scenes and dungeons only")
	flag.Parse()
	var a *pvf.Archive
	var err error
	if *cache != "" {
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "pvf" {
				panic("choose one of -pvf or -script-cache")
			}
		})
		a, err = pvf.OpenScriptCache(*cache)
	} else {
		a, err = pvf.LoadArchive(pvf.Options{Path: *source, MaxBytes: 2 * 1024 * 1024 * 1024})
	}
	if err != nil {
		panic(err)
	}
	defer a.Close()
	var timedItems []uint32
	if *permanent {
		timedItems, err = itemPeriods(a)
		if err != nil {
			panic(err)
		}
		fmt.Printf("permanent item templates=%d\n", len(timedItems))
	}
	a.SetPermanentItems(*permanent)
	if err = os.MkdirAll(*output, 0755); err != nil {
		panic(err)
	}
	write := func(name string, value any) {
		b, e := json.Marshal(value)
		if e != nil {
			panic(e)
		}
		if e = os.WriteFile(filepath.Join(*output, name), b, 0644); e != nil {
			panic(e)
		}
		fmt.Printf("written %s bytes=%d\n", name, len(b))
	}
	c, err := catalog.ImportStarter(a)
	if err != nil {
		panic(err)
	}
	// Source-backed skill definitions, including learned skills beyond initial grants.
	raw, err := a.Tokens("skill/skilllist.lst")
	if err != nil {
		panic(err)
	}
	lists, err := catalog.IndexedPaths(raw)
	if err != nil {
		panic(err)
	}
	for i := range c.Professions {
		p := &c.Professions[i]
		name, ok := lists[uint32(p.ID)]
		if !ok {
			panic(fmt.Errorf("missing skill list for job %d", p.ID))
		}
		tokens, e := a.Tokens("skill/" + name)
		if e != nil {
			panic(e)
		}
		paths, e := catalog.IndexedPaths(tokens)
		if e != nil {
			panic(e)
		}
		for id, path := range paths {
			if id == 0 || id > 65535 {
				continue
			}
			s, e := catalog.ReadScript(a, "skill/"+path)
			if e != nil {
				panic(e)
			}
			p.SkillDefinitions[uint16(id)] = s
		}
	}
	if *cache != "" {
		write("initial-hotbar.json", catalog.Hotbar{
			Source: a.Snapshot().Checksum, SourceInitialOrder: true, InitialVisibleSlots: 4,
			Reference: "Initial skill order and active skill definitions from the merged character scripts",
		})
	}
	d, err := catalog.ImportTutorialDungeons(a, c, -1)
	if err != nil {
		panic(err)
	}
	if *cache != "" {
		if err = addCachedLegacyTutorials(a, &c, &d); err != nil {
			panic(err)
		}
	}
	write("starter.json", c)
	if err = catalog.ImportAICharacters(a, &d); err != nil {
		panic(err)
	}
	// Final-scene conditions must be projected from this archive as well.
	// ImportTutorialDungeons alone has map actors but no cinematic end rules.
	sceneTokens, err := a.Tokens("list/cinematic.lst")
	if err != nil {
		panic(err)
	}
	scenePaths, err := catalog.IndexedPaths(sceneTokens)
	if err != nil {
		panic(err)
	}
	scenes := map[uint32]catalog.Script{}
	for id, path := range scenePaths {
		if !strings.Contains(strings.ToLower(strings.ReplaceAll(path, "\\", "/")), "cataclysm/newtutorial/") {
			continue
		}
		scene, e := catalog.ReadScript(a, path)
		if e != nil {
			panic(e)
		}
		scenes[id] = scene
	}
	catalog.ApplyTutorialBossFocus(&d, scenes)
	write("tutorial-cinematics.json", scenes)
	write("tutorial-dungeons.json", d)
	if *tutorialOnly {
		return
	}
	g, err := catalog.ImportGameplay(a, d)
	if err != nil {
		panic(err)
	}
	if err = g.ImportInitialEquipment(a, c); err != nil {
		panic(err)
	}
	if err = g.ImportTutorialRewards(a, d); err != nil {
		panic(err)
	}
	if err = g.ImportDisjoint(a); err != nil {
		panic(err)
	}
	w, err := catalog.ImportWorld(a)
	if err != nil {
		panic(err)
	}
	write("world.json", w)
	q, err := catalog.ImportQuests(a)
	if err != nil {
		panic(err)
	}
	write("quests.json", q)
	if err = g.ImportQuestEquipment(a, q); err != nil {
		panic(err)
	}
	// Quest rewards also include stackable items (not just equipment). Import
	// their real [stackable type]/[stack limit] definitions as one catalogue
	// batch; non-item reward types are owned by other modules and are skipped.
	stackPending, err := g.ImportQuestStackables(a, q)
	if err != nil {
		panic(err)
	}
	write("quest-stackables-pending.json", stackPending)
	qp, err := catalog.ReadScript(a, "n_quest/questparameter.etc")
	if err != nil {
		panic(err)
	}
	g.Rules[qp.Path] = qp
	maxLevel := uint32(20)
	if *cache != "" {
		maxLevel = 115
	}
	qd, pending, err := catalog.ImportQuestDungeons(a, q, maxLevel)
	if err != nil {
		panic(err)
	}
	if *cache != "" {
		qd, pending = extendMazes(a, q, qd, pending)
	}
	kept, skipped, err := g.ImportDungeonGameplay(a, qd)
	if err != nil {
		panic(err)
	}
	pending = append(pending, skipped...)
	write("quest-dungeons.json", kept)
	write("quest-dungeons-pending.json", pending)
	if *cache != "" {
		write("quest-coverage.json", questCoverage(q, kept, maxLevel))
		write("expert-jobs.json", importExperts(a))
		if err = g.ImportOrdinaryDropCandidates(a); err != nil {
			panic(err)
		}
		if _, ok := a.FindFile("etc/smartdroptablebylv.etc"); ok {
			if err = g.ImportSmartDropCandidates(a); err != nil {
				panic(err)
			}
		} else {
			g.PendingRules = append(g.PendingRules, "etc/smartdroptablebylv.etc")
		}
		write("gameplay-pending.json", g.PendingRules)
	}
	g.TimedItems = timedItems
	write("gameplay.json", g)
	random, err := catalog.ImportRandomOptions(a)
	if err != nil {
		panic(err)
	}
	write("random-options.json", random)
	adventure, err := catalog.ImportAdventureCollection(a)
	if err != nil {
		panic(err)
	}
	write("adventure-collection.json", adventure)
	shops, err := catalog.ImportShops(a)
	if err != nil {
		panic(err)
	}
	write("shops.json", shops)
	cera, err := catalog.ImportCeraShop(a)
	if err != nil {
		panic(err)
	}
	write("cerashop.json", cera)
	odyssey, err := catalog.ImportOdyssey(a)
	if err != nil {
		panic(err)
	}
	od, opending, err := catalog.ImportOdysseyDungeons(a, odyssey)
	if err != nil {
		panic(err)
	}
	odyssey.Pending = append(odyssey.Pending, opending...)
	write("odyssey.json", odyssey)
	write("odyssey-dungeons.json", od)
	write("source.json", a.Snapshot())
	fmt.Printf("source=%s professions=%d tutorials=%d legacy_selectors=%d mazes=%d items=%d\n", a.Snapshot().Checksum, len(c.Professions), len(d.Dungeons), len(c.LegacyTutorials), len(kept.Dungeons), len(g.Items))
}
