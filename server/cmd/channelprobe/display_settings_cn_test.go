package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"path/filepath"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestAccountDisplayCNRoundTrip(t *testing.T) {
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "display.sqlite")
	db, err := characters.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close() }()
	initial, err := accountDisplayCN(ctx, db)
	if err != nil || len(initial) != 8193 || initial[5] != 0 || initial[603] != 0 {
		t.Fatal("default settings must be unset", err)
	}
	// A captured C2377 group 18 is not a display setting and must not
	// overwrite any UI option, even when its values look like percentages.
	other := []byte{0, 0, 18, 4, 1, 0, 0, 0, 0, 0, 100, 0, 0, 0, 0, 0}
	if ack, e := saveDisplayCN(ctx, db, other); e == nil || ack != nil {
		t.Fatal("unrelated group accepted")
	}
	row := []byte{0, 1, 1, 4, 2, 0, 0, 0, 0x29, 1, 0, 0, 0, 0, 0x34, 0x12}
	ack, e := saveDisplayCN(ctx, db, row)
	if e != nil || len(ack) != 40 || !bytes.Equal(ack[17:21], row[8:12]) || !bytes.Equal(ack[23:27], row[12:16]) {
		t.Fatal(ack, e)
	}
	db.Close()
	db, err = characters.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	data, err := accountDisplayCN(ctx, db)
	if err != nil || data[5] != 1 || binary.LittleEndian.Uint16(data[7:]) != 0x1234 ||
		binary.LittleEndian.Uint16(data[601:]) != 0 || data[603] != 1 || data[900] != 1 {
		t.Fatal("missing values", err)
	}
	if _, packed, e := gamewire.PackNotificationCN(0, 2820, data); e != nil || !packed {
		t.Fatal("missing packed display snapshot", e)
	}
	if _, packed, e := gamewire.PackNotificationCN(1, 2377, ack); e != nil || packed {
		t.Fatal("unexpected packed response", e)
	}
	stop, cancel := context.WithCancel(ctx)
	cancel()
	if ack, e := saveDisplayCN(stop, db, row); e == nil || ack != nil {
		t.Fatal("acknowledged rejected change")
	}
}
