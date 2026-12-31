package main

import (
	"bytes"
	"context"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"errors"
	"golang.org/x/text/encoding/simplifiedchinese"
	"strings"
	"sync"
)

// C17 chat is the commit point: opening the speaker or cancelling it is free.
type shopMegaphoneSession struct {
	server, channel byte
	lastRole        int64
	lastSeq         uint16
	bus             *localMegaphones
	inbox           chan entryPacket
}

// Each game connection owns its encoder and sequence counter. Let the
// recipient flush its own notifications instead of writing across sessions.
// Only connections with a selected character are subscribed.
type localMegaphones struct {
	mu      sync.Mutex
	members map[*shopMegaphoneSession]chan entryPacket
}

func (m *shopMegaphoneSession) join(bus *localMegaphones) {
	m.leave()
	m.bus, m.inbox = bus, make(chan entryPacket, 64)
	bus.mu.Lock()
	defer bus.mu.Unlock()
	if bus.members == nil {
		bus.members = make(map[*shopMegaphoneSession]chan entryPacket)
	}
	bus.members[m] = m.inbox
}

func (m *shopMegaphoneSession) leave() {
	if bus := m.bus; bus != nil {
		bus.mu.Lock()
		delete(bus.members, m)
		bus.mu.Unlock()
	}
	m.bus, m.inbox, m.lastRole, m.lastSeq = nil, nil, 0, 0
}

func (m *shopMegaphoneSession) announce(op uint16, msg []byte) {
	if m.bus == nil {
		return
	}
	m.bus.mu.Lock()
	defer m.bus.mu.Unlock()
	for other, queue := range m.bus.members {
		if other == m {
			continue
		}
		select {
		case queue <- entryPacket{"megaphone", 0, op, msg}:
		default: // A stalled connection must not block the sender.
		}
	}
}

func (m *shopMegaphoneSession) flush(actor uint16, send func(byte, uint16, []byte) error) error {
	for range len(m.inbox) {
		p := <-m.inbox
		if p.ID == 12 {
			// N12 is a system notice on the recipient's own actor.
			p.Body = bytes.Clone(p.Body)
			binary.LittleEndian.PutUint16(p.Body[1:], actor)
		}
		if err := send(p.Kind, p.ID, p.Body); err != nil {
			return err
		}
	}
	return nil
}

const megaphoneHelp = "请在普通聊天输入「#喇叭 内容」，成功喊话消耗1个服务器喇叭。"

// Only paid chat or an explicit local command can spend the item. Leave all
// other C17 traffic (including #4171) to its existing handlers.
func megaphoneChat(p []byte, actor uint16) (kind byte, text string, handled bool) {
	if len(p) == 0 {
		return
	}
	native := p[0] == gamewire.ServerMegaphoneChat
	if !native && p[0] != 0 && p[0] != 3 {
		return
	}
	if len(p) < 16 || len(p)%16 != 0 {
		return 0, "", native
	}
	n := binary.LittleEndian.Uint32(p[7:])
	if n == 0 || n > 0x1fc || int(n)+11 > len(p) {
		return 0, "", native
	}
	raw := bytes.TrimSuffix(p[11:11+n], []byte{0})
	text, err := simplifiedchinese.GBK.NewDecoder().String(string(raw))
	kind = p[0]
	if !native {
		if text != "#喇叭" && !strings.HasPrefix(text, "#喇叭 ") {
			return 0, "", false
		}
		text = strings.TrimPrefix(text, "#喇叭")
	}
	sender := binary.LittleEndian.Uint16(p[1:])
	if err != nil || sender != 0 && sender != actor || len(bytes.Trim(p[11+n:], "\x00")) != 0 {
		return 0, "", true
	}
	return kind, strings.TrimSpace(text), true
}

func (m *shopMegaphoneSession) handle(s *characters.Store, r characters.Role, id uint16, p []byte, seq uint16, send func(byte, uint16, []byte) error) (bool, error) {
	if id == 44 {
		if len(p) < 11 || binary.LittleEndian.Uint32(p[7:]) != characters.ServerMegaphone {
			return false, nil
		}
	} else if id != 17 {
		return false, nil
	}

	notice := func(msg string) (bool, error) {
		b, err := gamewire.SystemNotice(uint16(r.ID), msg)
		if err != nil {
			return true, err
		}
		ack := characters.Refusal()
		if id == 44 {
			ack = shopMedicineRefusal44(p)
		}
		if err = send(1, id, ack); err != nil {
			return true, err
		}
		return true, send(0, 12, b)
	}
	if id == 44 {
		return notice(megaphoneHelp)
	}
	kind, text, ok := megaphoneChat(p, uint16(r.ID))
	if !ok {
		return false, nil
	}
	noticeID, msg, err := gamewire.ServerMegaphone(kind, m.server, m.channel, r, text)
	if err != nil {
		return notice("喊话内容无效，请缩短内容并使用纯文字。" + megaphoneHelp)
	}
	if r.ID == m.lastRole && seq == m.lastSeq {
		return true, send(1, 17, []byte{1})
	}
	item, err := s.UseServerMegaphone(context.Background(), r.ID)
	if errors.Is(err, characters.ErrMegaphoneLevel) {
		return notice("角色达到50级后才能使用服务器喇叭。")
	}
	if errors.Is(err, characters.ErrInsufficientStack) {
		return notice("背包中没有服务器喇叭。")
	}
	if err != nil {
		return notice("服务器喇叭使用失败，请稍后重试。")
	}
	m.lastRole, m.lastSeq = r.ID, seq
	m.announce(noticeID, msg)
	if err = send(0, noticeID, msg); err != nil {
		return true, err
	}
	if err = send(1, 17, []byte{1}); err != nil {
		return true, err
	}
	row := gamewire.EmptyItemRecord(item.Slot)
	if item.Quantity > 0 {
		row = gamewire.StoredItemRecord(item)
	}
	return true, send(0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{row}, false))
}
