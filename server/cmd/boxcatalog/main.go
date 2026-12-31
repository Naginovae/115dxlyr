package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

func main() {
	permanent := flag.Bool("permanent-items", false, "exclude item deadlines from generated catalogs")
	cachePath := flag.String("script-cache", "", "read-only merged SQLite script catalog")
	output := flag.String("out", "../data/catalog/boxes-v115.json", "destination JSON catalog")
	flag.Parse()
	check := func(e error) {
		if e != nil {
			panic(e)
		}
	}
	var a *pvf.Archive
	var e error
	if *cachePath != "" {
		a, e = pvf.OpenScriptCache(*cachePath)
	} else {
		a, e = pvf.LoadArchive(pvf.Options{Path: "../data/Script.inner.pvf", MaxBytes: 2 * 1024 * 1024 * 1024})
	}
	check(e)
	defer a.Close()
	a.SetPermanentItems(*permanent)
	if dst, err := os.Stat(*output); err == nil {
		src, err := os.Stat(a.Snapshot().Path)
		check(err)
		if os.SameFile(src, dst) {
			panic("output would overwrite input archive")
		}
	}
	t, e := a.Tokens("list/stackable.lst")
	check(e)
	st, e := catalog.IndexedPaths(t)
	check(e)
	t, e = a.Tokens("list/equipment.lst")
	check(e)
	eq, e := catalog.IndexedPaths(t)
	check(e)
	out := catalog.BoxRules{Source: a.Snapshot(), Boxes: map[uint32]catalog.ShopItem{}, Items: map[uint32]catalog.Item{}, Pending: map[uint32]string{}}
	resolve := func(id uint32) (catalog.Item, error) {
		if v, ok := out.Items[id]; ok {
			return v, nil
		}
		path, stack := st[id], true
		if path == "" {
			path, stack = eq[id], false
		}
		if path == "" {
			return catalog.Item{}, fmt.Errorf("missing reward index")
		}
		s, e := catalog.ResolveScript(a, path)
		if e != nil {
			return catalog.Item{}, e
		}
		return catalog.ProjectBoxItem(id, s, stack)
	}
	for id, path := range st {
		s, e := catalog.ResolveScript(a, path)
		if e != nil {
			out.Pending[id] = fmt.Sprintf("unresolved stackable source: %v", e)
			continue
		}
		kind := ""
		for i, c := range s.Cells {
			if c.Text == "[stackable type]" && i+1 < len(s.Cells) {
				kind = s.Cells[i+1].Text
				break
			}
		}
		if kind != "[booster]" && kind != "[booster selection]" && kind != "[cera booster]" {
			continue
		}
		box, e := catalog.ParseWeightedBox(id, s)
		if e != nil {
			out.Pending[id] = e.Error()
			continue
		}
		own, e := catalog.ProjectBoxItem(id, s, true)
		if e != nil {
			out.Pending[id] = e.Error()
			continue
		}
		valid, hasWeight := true, false
		for _, reward := range box.Booster {
			// openBoosterBatch explicitly rejects template 2. Do not drop
			// that outcome or renormalize the source probabilities.
			if reward.Weight > 0 && reward.Template == 2 {
				out.Pending[id] = "reward 2 is not grantable by channelprobe"
				valid = false
				break
			}
			hasWeight = hasWeight || reward.Weight > 0
			v, e := resolve(reward.Template)
			if e != nil {
				out.Pending[id] = fmt.Sprintf("reward%d: %v", reward.Template, e)
				valid = false
				break
			}
			if !v.Stackable && reward.Count != 1 {
				out.Pending[id] = "multiple equipment copies not projected"
				valid = false
				break
			}
			out.Items[v.ID] = v
		}
		if !valid {
			continue
		}
		if !hasWeight {
			out.Pending[id] = "no positive reward weight"
			continue
		}
		out.Boxes[id] = box
		out.Items[id] = own
	}
	// A dependency of a subsequently rejected box must not override the
	// gameplay catalog in channelprobe's item resolver.
	needed := make(map[uint32]bool)
	for id, box := range out.Boxes {
		needed[id] = true
		for _, reward := range box.Booster {
			needed[reward.Template] = true
		}
	}
	for id := range out.Items {
		if !needed[id] {
			delete(out.Items, id)
		}
	}
	b, e := json.Marshal(out)
	check(e)
	check(os.WriteFile(*output, b, 0600))
	_, e = catalog.LoadBoxRules(*output, out.Source.Checksum)
	check(e)
	fmt.Printf("scanned=%d supported_weighted=%d dependencies=%d pending=%d bytes=%d\n", len(st), len(out.Boxes), len(out.Items), len(out.Pending), len(b))
}
