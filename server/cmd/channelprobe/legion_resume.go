package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/world"
)

// Checkpoints contain server decisions, never a live scene, monster HP or
// an inventory. Reentry goes through the usual map and fame checks.
type legionCheckpoint struct {
	Schema             int
	Party              []byte
	Started            time.Time
	Encounter          uint64
	Step               legionStep
	ReadyAt, EnteredAt time.Time
	Retry              bool
	Last               int32
	View               gamewire.LegionState
	PreviousClear      time.Duration
	Awards             []legionCardReceipt
}

type legionCardReceipt struct {
	Phase          int32
	Mission        int16
	Recipe, Weight uint32
}

// One instance per channel connection. A new claim changes the stored
// version so that an old socket's deferred disconnect cannot rewind a run.
type legionRecovery struct {
	party   []byte
	awards  []legionCardReceipt
	store   *characters.Store
	entry   characters.LegionResume
	wait    time.Duration
	saved   time.Time
	session *legionSession
	run     *soloRun
	// A restored battle waits in camp. Keep the original clock until its
	// confirmed reentry or timeout; reconnecting cannot reset a timed card.
	suspended time.Time
}

func (r *legionRecovery) admission() *characters.LegionResume {
	if r.entry.Run == "" {
		return nil
	}
	return &r.entry
}

func (r *legionRecovery) snapshot(l *legionSession, started time.Time, encounter uint64) ([]byte, error) {
	c := legionCheckpoint{
		Schema: 1, Party: r.party, Started: started, Encounter: encounter, Step: l.step,
		ReadyAt: l.readyAt, EnteredAt: l.enteredAt, Retry: l.retryPending, Last: l.last,
		View: l.view, PreviousClear: l.previousClear, Awards: r.awards,
	}
	if !r.suspended.IsZero() {
		c.Step, c.EnteredAt = legionFighting, r.suspended
	}
	return json.Marshal(c)
}

func (r *legionRecovery) persist(now time.Time) error {
	if r.entry.Run == "" {
		return nil
	}
	if r.run.key != r.entry.Run || r.run.owner != r.entry.Role || !r.session.paid || r.session.content != r.entry.Content {
		return characters.ErrLegionResumeConflict
	}
	b, err := r.snapshot(r.session, r.run.started, r.run.encounter)
	if err != nil {
		return err
	}
	r.entry.State = b
	r.entry.Expires = now.Add(r.wait)
	if err = r.store.SaveLegionResume(context.Background(), &r.entry); err == nil {
		r.saved = now
	}
	return err
}

// Grace starts on a normal socket close. Periodic saves also bound the
// lifetime of a checkpoint after an unclean server exit.
func (r *legionRecovery) heartbeat(now time.Time) error {
	if r.entry.Run == "" || now.Sub(r.saved) < min(30*time.Second, r.wait/2) {
		return nil
	}
	return r.persist(now)
}

func (r *legionRecovery) disconnect(now time.Time) error {
	err := r.persist(now)
	*r = legionRecovery{}
	return err
}

func (r *legionRecovery) retire() error {
	if r.entry.Run == "" {
		return nil
	}
	err := r.store.FinishLegionResume(context.Background(), r.entry)
	// C2044 keeps the lobby and may be followed by another C2043.
	*r = legionRecovery{party: r.party}
	return err
}

func (r *legionRecovery) handle(now time.Time, all map[uint16]catalog.LegionSolo, role characters.Role, town *world.Session, id uint16, p []byte, ops legionOps, l *legionSession, run *soloRun, channel uint32, checksum string) ([]gamewire.RaidPacket, error) {
	if id == 12 && l.key == 0 {
		if _, err := gamewire.DecodeLegionParty(p); err != nil {
			return nil, err
		}
		if out, err := r.restore(now, all, role, town, l, run, channel, checksum); err != nil || len(out) > 0 {
			if err == nil && l.paid {
				out = append(out, gamewire.RaidPacket{Kind: 1, ID: 12, Body: []byte{1}})
			}
			return out, err
		}
	}
	if r.entry.Run != "" {
		if town == nil || !town.Transient || town.Role.ID != role.ID || town.Store != r.store ||
			role.ID != r.entry.Role || r.entry.Server != l.server ||
			r.entry.Channel != l.channel || channel != r.entry.ChannelType || checksum != r.entry.Source ||
			r.entry.Content != l.content || r.entry.Run != run.key || r.entry.Role != run.owner {
			return nil, characters.ErrLegionResumeConflict
		}
		if r.entry.Week != soloWeek(now, l.content) {
			if err := r.retire(); err != nil {
				return nil, err
			}
			return append(l.stop(ops), soloNotice(uint16(role.ID), "军团周期已重置，请重新开始。")), nil
		}
		if !r.suspended.IsZero() {
			if !l.readyAt.IsZero() && !now.Before(l.readyAt) {
				// Process a timeout in camp exactly as in the original map.
				l.step, l.inScene, l.enteredAt = legionFighting, true, r.suspended
				r.suspended, id, p = time.Time{}, 0, nil
			} else if id == gamewire.LegionSelectionOpcode(l.content) {
				return nil, entryDenied("请按原作战选择继续当前关卡。")
			}
		}
	}
	// The initial ready state is written inside ChargeLegionEntry. Even a
	// process exit between the debit and the first map packet is recoverable.
	if enter := ops.enter; enter != nil {
		ops.enter = func(rule catalog.LegionSolo, d catalog.Dungeon, first bool) ([]gamewire.RaidPacket, error) {
			if first && rule.DisconnectSeconds > 0 {
				if len(r.party) == 0 || checksum == "" || town.Store == nil || run.key != "" {
					return nil, fmt.Errorf("missing legion admission context")
				}
				initial, err := r.snapshot(l, now, 0)
				if err != nil {
					return nil, err
				}
				r.wait = time.Duration(rule.DisconnectSeconds) * time.Second
				r.entry = characters.LegionResume{
					Role: role.ID, Server: l.server, Channel: l.channel, ChannelType: channel,
					Run:     soloRunKey(role.ID, rule.Content, now),
					Content: rule.Content, Week: soloWeek(now, rule.Content), Source: checksum,
					Version: 1, Expires: now.Add(r.wait), State: initial,
				}
				r.store, r.session, r.run = town.Store, l, run
			} else if !first {
				if err := r.persist(now); err != nil {
					return nil, err
				}
			}
			out, err := enter(rule, d, first)
			if err != nil && first {
				*r = legionRecovery{party: r.party}
			}
			return out, err
		}
	}
	if settle := ops.settle; settle != nil {
		ops.settle = func(rule catalog.LegionSolo) (bool, error) {
			if err := r.persist(now); err != nil {
				return false, err
			}
			return settle(rule)
		}
	}
	var mission int16
	interruptedUntil := l.readyAt
	phase := l.view.Phase
	if int(l.view.Choice) < len(l.view.Offers) {
		mission = l.view.Offers[l.view.Choice].ID
	}
	out, err := l.handle(now, all, role, town, id, p, ops)
	if err != nil {
		return nil, err
	}
	if id == 12 {
		r.party = slices.Clone(p)
	} else if id == 13 {
		r.party = nil
	}
	if r.entry.Run == "" {
		return out, nil
	}
	if !l.paid || l.step > legionCleared || l.step == legionCleared && l.view.Phase == l.last {
		return out, r.retire()
	}
	if !r.suspended.IsZero() && l.step == legionFighting {
		// In particular preserve elapsed time for timed mission awards.
		l.enteredAt, l.readyAt = r.suspended, interruptedUntil
		r.suspended = time.Time{}
	}
	if len(l.awards) > len(r.awards) {
		a := l.awards[len(l.awards)-1]
		r.awards = append(r.awards, legionCardReceipt{phase, mission, a.Recipe, a.Weight})
	}
	return out, r.persist(now)
}

func (r *legionRecovery) restore(now time.Time, all map[uint16]catalog.LegionSolo, role characters.Role, town *world.Session, l *legionSession, run *soloRun, channel uint32, checksum string) ([]gamewire.RaidPacket, error) {
	if town == nil || town.Store == nil || !town.Transient || role.ID <= 0 || role.ID >= 65535 ||
		town.Role.ID != role.ID || l.key != 0 || run.key != "" || r.entry.Run != "" || checksum == "" {
		return nil, nil
	}
	ctx := context.Background()
	entry, err := town.Store.ClaimLegionResume(ctx, role.ID, l.server, l.channel, channel, soloWeek(now, 101), checksum, now)
	if err != nil || entry.Run == "" {
		return nil, err
	}
	rule, ok := all[entry.Content]
	if !ok || rule.Content != entry.Content || rule.Town != town.Position.Town || rule.DisconnectSeconds <= 0 {
		return nil, fmt.Errorf("legion resume channel or content mismatch")
	}
	var c legionCheckpoint
	if err = json.Unmarshal(entry.State, &c); err != nil {
		return nil, fmt.Errorf("invalid legion checkpoint: %w", err)
	}
	// Older 56.7 checkpoints omitted the CTP phase deadline. Recover the
	// exact source limit from the original entry time, not a fresh clock.
	if apocalypseRouteSupported567(rule) && c.Step == legionFighting && c.ReadyAt.IsZero() && c.View.Phase >= 0 && int(c.View.Phase) < len(c.View.Stages) && !c.EnteredAt.IsZero() {
		index := int(c.View.Stages[c.View.Phase].Index)
		if index < len(rule.Timeouts) && rule.Timeouts[index] > 0 {
			c.ReadyAt = c.EnteredAt.Add(time.Duration(rule.Timeouts[index]) * time.Second)
		}
	}
	awards, err := c.validate(rule, entry, now)
	if err != nil {
		return nil, err
	}
	used, err := town.Store.LegionEntryCount(ctx, role.ID, entry.Content, entry.Week)
	if err != nil {
		return nil, err
	}
	// Generate the native one-member roster but don't mutate the current
	// connection or move the player until reconstruction has succeeded.
	next := legionSession{server: l.server, channel: l.channel}
	place := *town
	out, err := next.handle(now, all, role, &place, 12, c.Party, legionOps{
		used: func(catalog.LegionSolo) (uint16, error) { return used, nil },
	})
	if err != nil {
		return nil, err
	}
	// On automatic login there was no C12 from the client. Only replay
	// its notifications. The manual C12 fallback acknowledges its own call.
	out = slices.DeleteFunc(out, func(p gamewire.RaidPacket) bool { return p.Kind == 1 && p.ID == 12 })
	next.step, next.view, next.last, next.paid = c.Step, c.View, c.Last, true
	next.retryPending, next.awards, next.previousClear = c.Retry, awards, c.PreviousClear
	var interrupted time.Time
	switch next.step {
	case legionCleared:
		// A boss died but the advance timer hadn't fired. Marking it
		// playable again would allow duplicate operation awards.
		if next.awaitingApocalypseGate() {
			next.readyAt = time.Time{}
		} else if _, err = next.advance(rule, legionOps{}); err != nil {
			return nil, err
		}
	case legionFighting:
		next.readyAt = c.ReadyAt
		if !next.readyAt.IsZero() && !now.Before(next.readyAt) {
			next.inScene = true
			if next.content == 107 && next.view.Phase == 1 && apocalypseRouteSupported567(rule) {
				apocalypseLatchClosed567(&next.view, now.Sub(c.EnteredAt))
			}
			noop := func() []gamewire.RaidPacket { return nil }
			if _, err = next.returnToCamp(rule, legionOps{camp: noop, exit: noop}, gamewire.RaidPacket{}); err != nil {
				return nil, err
			}
			if !next.paid {
				return []gamewire.RaidPacket{soloNotice(uint16(role.ID), "军团关卡已超时，重试次数已用完。")}, town.Store.FinishLegionResume(ctx, entry)
			}
		} else {
			next.step, interrupted = legionReady, c.EnteredAt
			if next.content == 107 && next.view.Phase == 1 && apocalypseRouteSupported567(rule) {
				apocalypseLatchClosed567(&next.view, now.Sub(c.EnteredAt))
				interrupted = time.Time{}
				next.readyAt = time.Time{}
				next.retryPending = true
			}
		}
	case legionSelecting:
		next.readyAt = c.ReadyAt
	}
	state, err := next.view.Packet()
	if err != nil {
		return nil, err
	}
	resumed := soloRun{key: entry.Run, started: c.Started, owner: role.ID, content: entry.Content, stage: int(next.view.Phase), encounter: c.Encounter}
	pending := legionRecovery{party: c.Party, awards: c.Awards, entry: entry, store: town.Store, wait: time.Duration(rule.DisconnectSeconds) * time.Second,
		session: &next, run: &resumed, suspended: interrupted}
	if err = pending.persist(now); err != nil {
		return nil, err
	}
	*l, *run, *r = next, resumed, pending
	r.session, r.run = l, run
	town.Position = place.Position
	return append(out, state, soloNotice(uint16(role.ID), fmt.Sprintf("已恢复军团第 %d 关，继续挑战不再扣除入场次数和疲劳。", l.view.Phase+1))), nil
}

func (c legionCheckpoint) validate(rule catalog.LegionSolo, e characters.LegionResume, now time.Time) ([]catalog.RaidReward, error) {
	v := c.View
	content := rule.Content
	req, err := gamewire.DecodeLegionParty(c.Party)
	if err != nil || req.Content != content || v.Content != content || c.Schema != 1 || c.Started.IsZero() ||
		c.Started.After(now) || soloWeek(c.Started, content) != e.Week ||
		e.Run != soloRunKey(e.Role, content, c.Started) ||
		c.PreviousClear < 0 || c.Step < legionWaiting || c.Step > legionCleared || v.VenusEarlyEnd ||
		v.Phase < 0 || v.Phase > c.Last || int(c.Last) >= len(v.Stages) || c.Step == legionCleared && v.Phase == c.Last ||
		rule.RetryLimit >= 0 && int32(v.Retries) > rule.RetryLimit {
		return nil, fmt.Errorf("invalid legion checkpoint identity or phase")
	}
	if _, err = v.Packet(); err != nil {
		return nil, err
	}
	order := rule.Order(c.Started)
	if len(order) != len(v.Stages) || len(order) > 6 {
		return nil, fmt.Errorf("legion checkpoint stage table changed")
	}
	cleared := v.Phase
	if c.Step == legionCleared {
		cleared++
	}
	if content == 107 {
		if err := apocalypseValidatePath567(v); err != nil {
			return nil, err
		}
	}
	for i, stage := range v.Stages {
		status := int32(0)
		if int32(i) < cleared {
			status = 1
		} else if int32(i) > v.Phase {
			status = 2
		}
		if content == 107 {
			status = apocalypseStageExpected567(v, int32(i), c.Step == legionCleared)
		}
		if stage.Status != status || int(stage.Index) >= len(rule.Maps) || rule.Maps[stage.Index].ID != stage.Dungeon ||
			content != 101 && order[i] != stage.Index || content == 101 && !slices.Contains(order, stage.Index) ||
			slices.ContainsFunc(v.Stages[:i], func(s gamewire.LegionStage) bool { return s.Index == stage.Index }) ||
			content == 107 && ((status == 1 && v.PhaseMarks[i] != 1) || (status != 1 && (v.PhaseMarks[i] != 0 || v.ClearMilliseconds[i] != 0))) {
			return nil, fmt.Errorf("invalid legion checkpoint stage %d", i)
		}
	}
	if c.Step == legionFighting {
		index := v.Stages[v.Phase].Index
		if c.EnteredAt.Before(c.Started) || c.EnteredAt.After(now) || c.Retry || c.Encounter == 0 ||
			!c.ReadyAt.IsZero() && c.ReadyAt.Before(c.EnteredAt) ||
			int(index) < len(rule.Timeouts) && rule.Timeouts[index] > 0 && (c.ReadyAt.IsZero() || c.ReadyAt.After(c.EnteredAt.Add(time.Duration(rule.Timeouts[index])*time.Second))) {
			return nil, fmt.Errorf("invalid legion battle clock")
		}
	}
	if c.Step == legionSelecting && c.ReadyAt.IsZero() || c.Step <= legionSelecting && v.Choice != 255 {
		return nil, fmt.Errorf("invalid legion selection")
	}
	if content >= 106 {
		// A Venus difficulty can be reselected after failing its first
		// stage. No other paid run may have a pending difficulty choice.
		reselect := content == 106 && c.Step == legionSelecting && c.Retry && v.Phase == 0
		_, valid := rule.WithDifficulty(v.Choice)
		if !reselect && (!valid || c.Last != legionLastPhase(content, v.Choice)) ||
			content == 106 && v.Submode != 1 && !slices.Contains(rule.HPMultiples, v.Submode) ||
			content == 107 && (v.Role > 2 || cleared > 0 && v.Role == 0) {
			return nil, fmt.Errorf("invalid legion difficulty or role")
		}
	} else if c.Last != int32(len(order)-1) || content == 105 && v.Choice != 0 {
		return nil, fmt.Errorf("invalid legion stage count or hard mode")
	}
	if content <= 104 {
		if len(v.Offers) < 3 || c.Step >= legionReady && int(v.Choice) >= len(v.Offers) ||
			(content == 103 || content == 104) && len(v.History) != 3 {
			return nil, fmt.Errorf("invalid legion operation selection")
		}
		for _, offer := range v.Offers {
			if !slices.ContainsFunc(rule.Missions, func(m catalog.LegionMission) bool {
				return m.ID == offer.ID && m.Fixed == offer.Fixed && offer.Value >= m.Value && offer.Value <= m.Max &&
					(int(offer.Value)-int(m.Value))%max(1, int(m.Step)) == 0
			}) {
				return nil, fmt.Errorf("unknown legion operation %d", offer.ID)
			}
		}
	}
	var awards []catalog.RaidReward
	last := int32(-1)
	for _, a := range c.Awards {
		card, ok := rule.ResumeMissionAward(a.Mission, a.Recipe, a.Weight)
		if !ok || a.Phase <= last || a.Phase >= cleared ||
			(content == 103 || content == 104) && v.History[a.Phase].ID != a.Mission {
			return nil, fmt.Errorf("invalid legion operation award")
		}
		awards = append(awards, card)
		last = a.Phase
	}
	return awards, nil
}
