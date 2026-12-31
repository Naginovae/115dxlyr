package main

import (
	"bytes"
	"encoding/binary"
	"testing"

	"dnflocal/internal/channel"
	"dnflocal/internal/gamewire"
)

func TestCNChannelHelloIsOnlyInitialization(t *testing.T) {
	var last []byte
	for _, cfg := range []channel.Config{
		{ServerID: 2, ChannelID: 33, Type: 22},
		{ServerID: 2, ChannelID: 80, Type: 111},
		{ServerID: 2, ChannelID: 33, Type: 22},
	} {
		wire, s, err := prepareChannelHello(cfg, true)
		if err != nil {
			t.Fatal(err)
		}
		if len(wire) < 20+gamewire.ChannelInfoSessionKeyBytes || wire[0] != 0 ||
			binary.LittleEndian.Uint16(wire[1:]) != 1 ||
			int(binary.LittleEndian.Uint32(wire[3:])) != len(wire) {
			t.Fatal("invalid first CHANNELINFO frame")
		}
		if len(s.keys) != gamewire.ChannelInfoSessionKeyBytes || bytes.Equal(s.keys, last) {
			t.Fatal("missing or reused connection state")
		}
		last = s.keys
		if s.cfg.ServerID != cfg.ServerID || s.cfg.ChannelID != cfg.ChannelID {
			t.Fatal("wrong listener identity")
		}
		// The same socket must not start a new login after S1 or on reselect.
		for range 2 {
			_, sent, err := s.SendOnce(func(byte, uint16, []byte) error {
				t.Fatal("duplicate N1")
				return nil
			})
			if err != nil || !sent {
				t.Fatalf("post-login: sent=%v err=%v", sent, err)
			}
		}
	}
}

func TestCNChannelHelloRefusesInvalidIdentity(t *testing.T) {
	if wire, _, err := prepareChannelHello(channel.Config{}, true); err == nil || len(wire) != 0 {
		t.Fatal("channel identity must be complete before login")
	}
}

func TestSeparateChannelHelloStillPublishesAfterLogin(t *testing.T) {
	cfg := channel.Config{ServerID: 1, ChannelID: 11}
	hello, s, err := prepareChannelHello(cfg, false)
	if err != nil || len(hello) == 0 || s.sent {
		t.Fatalf("legacy hello: err=%v", err)
	}
	for n := range 2 {
		calls := 0
		_, sent, err := s.SendOnce(func(kind byte, id uint16, body []byte) error {
			calls++
			if kind != 0 || id != 1 || !bytes.Contains(body, s.keys) {
				t.Fatal("inconsistent channel announcement")
			}
			return nil
		})
		if err != nil || sent != (n == 1) || calls != 1-n {
			t.Fatalf("step %d: sent=%v calls=%d err=%v", n, sent, calls, err)
		}
	}
}
