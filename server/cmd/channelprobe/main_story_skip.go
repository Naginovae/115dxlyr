package main

import (
	"bytes"
	"context"
	"fmt"
	"time"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/quest"
)

const (
	clearQuestTicket     = 1422
	requestQuestAutoSkip = 2279
)

// Both DNF18 F1 confirmations sent CMD2279 after the CMD1422 ACK.
// US CMD2278 is a different action in this CN build.
func isStorySkipCommand(kind byte, id uint16) bool {
	return kind == 1 && (id == clearQuestTicket || id == requestQuestAutoSkip)
}

// A preview, a different connection, or an unsolicited confirmation
// cannot consume a ticket or mark any quest as completed.
type storySkipGate struct {
	role  int64
	until time.Time
	empty bool
}

func (g *storySkipGate) handle(now time.Time, q *quest.Session, inTown bool, cmd uint16, body []byte) ([]quest.Packet, []uint16, error) {
	previous := *g
	*g = storySkipGate{}
	if !inTown || q == nil || q.Store == nil || q.Role.ID <= 0 || q.Role.Mode != characters.CharacterModeOrdinary {
		return nil, nil, fmt.Errorf("请在普通角色回到城镇后操作")
	}
	ctx := context.Background()
	switch cmd {
	case clearQuestTicket:
		if !bytes.Equal(body, make([]byte, 8)) {
			return nil, nil, fmt.Errorf("仅支持任务手册中的免费主线跳过")
		}
		plan, err := q.Store.PreviewMainStory(ctx, q.Role.ID, q.Starter, q.Catalog)
		if err != nil {
			return nil, nil, err
		}
		// The CN growth-route prompt also prepares a skip on characters
		// already caught up. It needs the normal ACK to finish its choice.
		*g = storySkipGate{role: q.Role.ID, until: now.Add(time.Minute), empty: len(plan) == 0}
		return []quest.Packet{{Name: "story_skip_ready", Kind: 1, ID: clearQuestTicket, Body: []byte{1, 0, 0, 0, 0, 0, 0, 0}}}, nil, nil
	case requestQuestAutoSkip:
		// PastQuestsCn115 accepts an empty body or one all-zero block.
		if (len(body) != 0 && !bytes.Equal(body, make([]byte, 8))) || previous.role != q.Role.ID || !now.Before(previous.until) {
			return nil, nil, fmt.Errorf("请在任务手册中重新确认完成主线任务")
		}
		// Never apply a newly unlocked chain after an empty preview.
		var ids []uint16
		if !previous.empty {
			var err error
			ids, err = q.Store.SkipMainStory(ctx, q.Role.ID, q.Starter, q.Catalog)
			if err != nil {
				return nil, nil, err
			}
		}
		packets, err := q.RefreshAfterStorySkip()
		if err != nil {
			return nil, ids, err
		}
		if len(ids) == 0 {
			return packets, nil, nil
		}
		message := fmt.Sprintf("已完成 %d 个主线任务，未领取任务奖励。", len(ids))
		if p, err := gamewire.SystemNotice(uint16(q.Role.ID), message); err == nil {
			packets = append(packets, quest.Packet{Name: "story_skip_notice", ID: 12, Body: p})
		}
		return packets, ids, nil
	default:
		return nil, nil, fmt.Errorf("unknown main story command %d", cmd)
	}
}
