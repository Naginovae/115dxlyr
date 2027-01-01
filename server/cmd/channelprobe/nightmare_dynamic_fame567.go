package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"dnflocal/internal/characters"
)

const nightmareFameFloor567 = uint32(71179)
const nightmareFameSource567 = "local-percentile:top-3%-all-level115-roles:current-native-roster-fame"

// Snapshot month is the existing challenge rotation boundary (China 06:00).
func nightmareFamePeriod567(t time.Time) string {
	return t.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour).Format("2006-01")
}

type nightmareFameMember567 struct {
	Role int64  `json:"role"`
	Fame uint32 `json:"fame"`
}
type nightmareFameSnapshot567 struct {
	Version    int                      `json:"version"`
	Source     string                   `json:"source"`
	Period     string                   `json:"period"`
	CapturedAt time.Time                `json:"captured_at"`
	Members    []nightmareFameMember567 `json:"members"`
	CutoffRank int                      `json:"cutoff_rank"`
	Fame       uint32                   `json:"fame"`
}

func newNightmareFameSnapshot567(now time.Time, members []nightmareFameMember567) (nightmareFameSnapshot567, error) {
	if len(members) == 0 {
		return nightmareFameSnapshot567{}, fmt.Errorf("no eligible level-115 local characters")
	}
	members = append([]nightmareFameMember567(nil), members...)
	seen := map[int64]bool{}
	for _, m := range members {
		if m.Role <= 0 || m.Fame == 0 || m.Fame >= 0x7fffffff || seen[m.Role] {
			return nightmareFameSnapshot567{}, fmt.Errorf("invalid or duplicate local fame sample role=%d", m.Role)
		}
		seen[m.Role] = true
	}
	sort.Slice(members, func(i, j int) bool {
		if members[i].Fame == members[j].Fame {
			return members[i].Role < members[j].Role
		}
		return members[i].Fame > members[j].Fame
	})
	rank := (3*len(members) + 99) / 100
	return nightmareFameSnapshot567{1, nightmareFameSource567, nightmareFamePeriod567(now), now.UTC(), members, rank, max(nightmareFameFloor567, members[rank-1].Fame)}, nil
}

type nightmareDynamicFame567 struct {
	mu     sync.Mutex
	dir    string
	sample func() ([]nightmareFameMember567, error)
	cached nightmareFameSnapshot567
}

// One immutable snapshot per real period, captured on first available tick.
// Missing historical periods are never fabricated. A restart reads exactly
// the previous snapshot, rather than letting temporary unequip lower a gate.
func (s *nightmareDynamicFame567) resolve(now time.Time) (nightmareFameSnapshot567, error) {
	if s == nil {
		return nightmareFameSnapshot567{Fame: nightmareFameFloor567}, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	period := nightmareFamePeriod567(now)
	if s.cached.Period == period {
		return s.cached, nil
	}
	path := filepath.Join(s.dir, period+".json")
	data, e := os.ReadFile(path)
	if e == nil {
		var snap nightmareFameSnapshot567
		if e = json.Unmarshal(data, &snap); e != nil {
			return snap, e
		}
		expected, e := newNightmareFameSnapshot567(snap.CapturedAt, snap.Members)
		if e != nil {
			return snap, e
		}
		if snap.Version != expected.Version || snap.Source != expected.Source || snap.Period != period || expected.Period != period || snap.Fame != expected.Fame || snap.CutoffRank != expected.CutoffRank || snap.CapturedAt.After(now) {
			return snap, fmt.Errorf("invalid monthly nightmare fame snapshot %s", period)
		}
		s.cached = snap
		return snap, nil
	}
	if !os.IsNotExist(e) {
		return nightmareFameSnapshot567{}, e
	}
	members, e := s.sample()
	if e != nil {
		return nightmareFameSnapshot567{}, e
	}
	snap, e := newNightmareFameSnapshot567(now, members)
	if e != nil {
		return snap, e
	}
	if e = os.MkdirAll(s.dir, 0700); e != nil {
		return snap, e
	}
	data, e = json.MarshalIndent(snap, "", "  ")
	if e != nil {
		return snap, e
	}
	temp, e := os.CreateTemp(s.dir, ".nightmare-fame-*")
	if e != nil {
		return snap, e
	}
	defer os.Remove(temp.Name())
	if _, e = temp.Write(data); e == nil {
		e = temp.Sync()
	}
	if closeErr := temp.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return snap, e
	}
	if e = os.Rename(temp.Name(), path); e != nil {
		return snap, e
	}
	s.cached = snap
	fmt.Printf("nightmare local monthly fame period=%s captured=%s population=%d cutoff_rank=%d fame=%d source=%s\n", period, now.Format(time.RFC3339), len(members), snap.CutoffRank, snap.Fame, snap.Source)
	return snap, nil
}

func actualNightmareFameMembers567(store *characters.Store, refresh func(int64) error) ([]nightmareFameMember567, error) {
	ctx := context.Background()
	roles, e := store.List(ctx)
	if e != nil {
		return nil, e
	}
	out := make([]nightmareFameMember567, 0, len(roles))
	for _, r := range roles {
		if r.Level < 115 {
			continue
		}
		if e = refresh(r.ID); e != nil {
			return nil, e
		}
		items, e := store.Items(ctx, r.ID)
		if e != nil {
			return nil, e
		}
		if e = collectBoxes567.ensure(r.ID); e != nil {
			return nil, e
		}
		fame, missing := wornFameForRole567(r.ID, items, r.Level)
		if len(missing) > 0 {
			return nil, fmt.Errorf("nightmare monthly fame role=%d unresolved templates=%v", r.ID, missing)
		}
		out = append(out, nightmareFameMember567{r.ID, fame})
	}
	return out, nil
}

// The client's N2399 table is destructive: retain the complete exact 3-row
// snapshot, modifying only the five active challenge gates (not weekly/Gold).
func withNightmareMonthlyFame567(base []byte, fame uint32) ([]byte, error) {
	if fame < nightmareFameFloor567 || fame >= 0x7fffffff || len(base) < 4 || len(base) != 4+28*int(binary.LittleEndian.Uint32(base)) {
		return nil, fmt.Errorf("invalid monthly nightmare fame packet")
	}
	out := append([]byte(nil), base...)
	seen := map[uint32]bool{}
	for at := 4; at < len(out); at += 28 {
		id := binary.LittleEndian.Uint32(out[at:])
		if id != 100004530 && id != 100004531 {
			continue
		}
		if seen[id] {
			return nil, fmt.Errorf("duplicate nightmare fame key")
		}
		seen[id] = true
		for i := 0; i < 5; i++ {
			binary.LittleEndian.PutUint32(out[at+4+i*4:], fame)
		}
	}
	if len(seen) != 2 {
		return nil, fmt.Errorf("missing actual challenge fame keys")
	}
	return out, nil
}
