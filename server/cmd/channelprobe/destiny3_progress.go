package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
)

// The 56.7 profile includes the event grid, spawn and reward scripts in
// addition to the town export. Never fall back to II's board or items.
type destiny3Rules struct {
	grids   *catalog.Destiny3Grids
	rewards *catalog.Destiny3Rewards
	source  string
	choices [5][][2]byte
}

func loadDestiny3Rules(path, source string, gameplay *catalog.Gameplay, permanent bool) (*destiny3Rules, error) {
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		return nil, err
	}
	defer a.Close()
	a.SetPermanentItems(permanent)
	if a.Snapshot().Checksum != destiny3Source567 || len(source) != 64 {
		return nil, fmt.Errorf("destiny III rules require matching 56.7 catalogs")
	}
	r := &destiny3Rules{source: source}
	if r.grids, err = catalog.ImportDestiny3Grids(a); err != nil {
		return nil, err
	}
	if r.rewards, err = catalog.ImportDestiny3Rewards(a); err != nil {
		return nil, err
	}
	for stage := range r.choices {
		for grid := 0; grid < 10; grid++ {
			for preset := 0; preset < 5; preset++ {
				if n, ok := r.grids.Node(stage+1, grid, preset, 0); ok && n.Type == 1 {
					r.choices[stage] = append(r.choices[stage], [2]byte{byte(grid), byte(preset)})
				}
			}
		}
		if len(r.choices[stage]) == 0 {
			return nil, fmt.Errorf("no destiny III boards for phase %d", stage+1)
		}
	}
	if err := r.installClearItem(gameplay); err != nil {
		return nil, err
	}
	return r, nil
}

// Only the common phase reward goes into regular inventory. The other
// templates in the event archive include run-local relics and shop costs.
func (r *destiny3Rules) installClearItem(g *catalog.Gameplay) error {
	id := r.rewards.Phases[0].Item
	item, ok := r.rewards.Items[id]
	if !ok || id == 0 || id != item.ID || !item.Stackable || item.Kind != "[waste]" {
		return fmt.Errorf("invalid destiny III clear reward %d", id)
	}
	for _, phase := range r.rewards.Phases {
		if phase.Item != id || phase.Count == 0 || phase.Count > item.StackLimit {
			return fmt.Errorf("inconsistent destiny III clear reward %d", phase.Item)
		}
	}
	old, present := g.Items[id]
	if present && (old.Kind != item.Kind || !old.Stackable || old.StackLimit != item.StackLimit) {
		return fmt.Errorf("destiny III reward conflicts with existing item %d", id)
	}
	if !present {
		if g.Items == nil {
			g.Items = make(map[uint32]catalog.Item)
		}
		g.Items[id] = item
	}
	if !slices.Contains(g.TimedItems, id) {
		g.TimedItems = append(g.TimedItems, id)
	}
	return nil
}

type destiny3Continuation byte

const (
	destiny3Undecided destiny3Continuation = iota
	destiny3Leaving
	destiny3Endless
	destiny3EndlessDone
)

type destiny3Run struct {
	scene           *tutorial.Session
	rules           *destiny3Rules
	combat          gamewire.Destiny3Combat
	effects         catalog.Destiny3Effects567
	scalar567       bool
	key             string
	boards          [5][2]byte
	seen            [5]uint16
	paid            [5][2]uint32
	relics          [5]destiny3RelicDrop
	completed, last int
	score, earned   uint32
	finished        bool
	continuation    destiny3Continuation
	floor           byte
}

func (rules *destiny3Rules) start(scene *tutorial.Session, now time.Time) *destiny3Run {
	r := &destiny3Run{
		scene: scene, rules: rules, last: -1,
		key: fmt.Sprintf("destiny3-%d-%d", scene.Role, now.UnixNano()),
	}
	for s, choices := range rules.choices {
		r.boards[s] = choices[rand.IntN(len(choices))]
	}
	return r
}

// C1945 is produced when a node finishes and the board opens again. C39
// only retires individual actors. Neither C39 nor a request to view C1895
// is sufficient for credit. The server computes scores from its own route.
func (r *destiny3Run) node(body []byte, now time.Time) error {
	stage, id, _, err := gamewire.DecodeDestiny3Node(body)
	if err != nil {
		return err
	}
	if r == nil || r.scene == nil || !inDestiny3(r.scene, r.scene.Role) || !r.scene.Loaded || r.scene.PlayerDead() {
		return fmt.Errorf("destiny III node outside a live scene")
	}
	mask := uint16(1) << id
	if r.seen[stage]&mask != 0 {
		return nil
	}
	if r.finished || stage != r.completed {
		return fmt.Errorf("unexpected destiny III progress %d/%d", stage, id)
	}
	b := r.boards[stage]
	phase, grid, preset := stage+1, int(b[0]), int(b[1])
	n, ok := r.rules.grids.Node(phase, grid, preset, id)
	// 56.7.15 reports the start of board one, but after a boss the
	// next C1945 normally names a neighbour of the new start. Accept
	// both forms, without skipping any edge or crediting a rejected move.
	from, score := r.last, r.score
	if stage > 0 && from < 0 && id != 0 {
		start, valid := r.rules.grids.Node(phase, grid, preset, 0)
		if !valid || start.Type != 1 {
			return fmt.Errorf("invalid destiny III start on phase %d", phase)
		}
		from = 0
		mask |= 1
		score += r.rules.rewards.NodePoints[stage][start.Type]
	}
	if !ok || (from < 0 && id != 0) || (from >= 0 && !r.rules.grids.CanMove(phase, grid, preset, from, id)) {
		return fmt.Errorf("invalid destiny III path %d: %d -> %d", phase, r.last, id)
	}
	score += r.rules.rewards.NodePoints[stage][n.Type]
	if n.Type == 3 {
		if len(n.Next) != 0 || len(n.WaveIDs) == 0 || r.last <= 0 {
			return fmt.Errorf("destiny III missing phase boss")
		}
		// Publish the terminal node only after the payout and quest update
		// commit. Retrying this same node after a database failure is safe.
		out, err := r.scene.Store.SettleDestiny3Stage(context.Background(), r.scene.Role, r.key,
			phase, score, now, r.rules.rewards, r.rules.source)
		if err != nil {
			return err
		}
		r.relics[stage].item = out.Relic
		r.completed = phase
		r.last = -1
		r.earned += out.Points
		if out.Paid[stage] {
			p := r.rules.rewards.Phases[stage]
			r.paid[stage] = [2]uint32{p.Item, p.Count}
		}
	} else {
		r.last = id
	}
	r.score = score
	r.seen[stage] |= mask
	return nil
}

// A committed boss node owns the reward. The subsequent death of the drop
// actor (C39) and the pickup animation (C43) can be absent or arrive late.
// Publish the new collection and points immediately, even on the final board.
func (r *destiny3Run) handleNode(body []byte, now time.Time, send attendanceSender, log func(map[string]any)) (bool, error) {
	before := r.completed
	if err := r.node(body, now); err != nil || r.completed == before {
		return true, err
	}
	log(map[string]any{"kind": "destiny3_stage_committed", "role": r.scene.Role, "run": r.key, "completed": r.completed,
		"earned": r.earned, "reward": r.paid[before], "relic": r.relics[before].item})
	return r.rules.syncGrowth(r.scene.Store, r.scene.Role, now, send, log), nil
}

// The result request carries the current phase (zero based), not a number
// of victories. On defeat only the stages already committed are displayed.
func (r *destiny3Run) result(body []byte) ([]byte, error) {
	stage, err := gamewire.DecodeDestiny3Result(body)
	if err != nil {
		return nil, err
	}
	if r == nil || r.scene == nil || !inDestiny3(r.scene, r.scene.Role) || !r.scene.Loaded ||
		(stage != r.completed && (stage != r.completed-1 || r.last >= 0)) {
		return nil, fmt.Errorf("unexpected destiny III result phase %d", stage)
	}
	r.finished = true
	return gamewire.Destiny3ResultReply(r.completed, r.earned, r.paid), nil
}

// A successful S2501 starts the next mode on the client. Never send that
// ACK for Exit (the client immediately follows it with C72), or twice for
// a repeated click. Keep the same scene, build and five boss receipts.
func (r *destiny3Run) endless(op uint16, body []byte) ([]byte, error) {
	value, err := gamewire.DecodeDestiny3Endless(op, body)
	if err != nil {
		return nil, err
	}
	if r == nil || r.scene == nil || !inDestiny3(r.scene, r.scene.Role) || !r.scene.Loaded || !r.finished {
		return nil, fmt.Errorf("destiny III continuation without a settled scene")
	}
	if op == 2501 && value == 0 {
		r.continuation = destiny3Leaving
		return nil, nil
	}
	if r.completed != len(r.boards) || r.continuation == destiny3Leaving {
		return nil, fmt.Errorf("destiny III endless requires a full clear in this run")
	}
	switch op {
	case 2501:
		if r.continuation != destiny3Undecided {
			return nil, nil
		}
		if r.scene.PlayerDead() {
			return nil, fmt.Errorf("destiny III cannot continue after defeat")
		}
		r.continuation = destiny3Endless
		return []byte{1}, nil
	case 2502:
		if r.continuation != destiny3Endless || r.scene.PlayerDead() {
			return nil, fmt.Errorf("destiny III floor outside live endless mode")
		}
		if value <= r.floor {
			return []byte{1}, nil
		}
		if value != r.floor+1 {
			return nil, fmt.Errorf("unexpected destiny III floor %d after %d", value, r.floor)
		}
		if err := r.scene.Store.RecordDestiny3Floor(context.Background(), r.scene.Role, r.key, value, r.rules.source); err != nil {
			return nil, err
		}
		r.floor = value
		return []byte{1}, nil
	case 2503:
		if r.continuation != destiny3Endless && r.continuation != destiny3EndlessDone {
			return nil, fmt.Errorf("destiny III endless result before entry")
		}
		r.continuation = destiny3EndlessDone
		return []byte{1, r.floor, 0}, nil
	}
	return nil, fmt.Errorf("invalid destiny III continuation command %d", op)
}

func (r *destiny3Run) handleEndless(op uint16, body []byte, now time.Time, activity *activitySession, send attendanceSender, log func(map[string]any)) (bool, error) {
	oldFloor, oldState := r.floor, r.continuation
	reply, err := r.endless(op, body)
	if err != nil {
		return send(1, op, characters.Refusal()) == nil, err
	}
	if reply != nil && send(1, op, reply) != nil {
		return false, nil
	}
	if oldFloor == r.floor && oldState == r.continuation {
		return true, nil
	}
	log(map[string]any{"kind": "destiny3_continuation", "role": r.scene.Role, "run": r.key,
		"command": op, "state": r.continuation, "floor": r.floor})
	if r.floor == 0 || r.continuation == destiny3Leaving {
		return true, nil
	}
	if !r.rules.syncGrowth(r.scene.Store, r.scene.Role, now, send, log) {
		return false, nil
	}
	if activity.trialMissions567 && (r.floor == 8 || r.continuation == destiny3EndlessDone) {
		_, err := activity.trialPanel567(now, characters.Destiny3MissionStep{})
		activity.report("trial-endless", err)
	}
	return true, nil
}
