package main

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestSortLock567ActualVault(t *testing.T) {
	src := os.Getenv("DNF_TEST_MIGRATED_SAVE")
	if src == "" {
		t.Skip("requires actual migrated fixture")
	}
	ck := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "locks.sqlite")
	in, e := os.Open(src)
	ck(e)
	out, e := os.Create(path)
	ck(e)
	_, e = io.Copy(out, in)
	ck(e)
	ck(in.Close())
	ck(out.Close())
	db, e := characters.Open(path)
	ck(e)
	defer db.Close()
	list, e := db.Items(ctx, 1)
	ck(e)
	old, ok := findSlotItem(list, 2, 257)
	if !ok || old.Template != 100070983 || !characters.IsSortLocked567(old.State) {
		t.Fatal("real vault locked item missing")
	}
	other, ok := findSlotItem(list, 2, 259)
	if !ok || !characters.IsSortLocked567(other.State) {
		t.Fatal("neighbor lock fixture")
	}
	request := make([]byte, 8)
	request[0] = 2
	binary.LittleEndian.PutUint16(request[1:], 257)
	res, e := processSortLock567(ctx, db, 1, 706, request, 1, "test-session-a")
	ck(e)
	if !bytes.Equal(res.Response, []byte{1, 2, 1, 1, 0, 0, 0, 0}) {
		t.Fatal("legacy unlock receipt")
	}
	replay, e := processSortLock567(ctx, db, 1, 706, request, 1, "test-session-a")
	ck(e)
	if !replay.Replayed {
		t.Fatal("unlock replay")
	}
	ck(db.Close())
	db, e = characters.Open(path)
	ck(e)
	defer db.Close()
	list, e = db.Items(ctx, 1)
	ck(e)
	new, ok := findSlotItem(list, 2, 257)
	if !ok || new.ID != old.ID {
		t.Fatal("item identity changed")
	}
	want := bytes.Clone(old.State)
	want[96] = 0
	if !bytes.Equal(want, new.State) {
		t.Fatal("unlock changed non-sort fields")
	}
	neighbor, ok := findSlotItem(list, 2, 259)
	if !ok || !bytes.Equal(other.State, neighbor.State) {
		t.Fatal("neighbor item affected")
	}
	if _, e = processSortLock567(ctx, db, 2, 705, request, 1, "another-role"); e == nil {
		t.Fatal("other role locked vault slot")
	}
	// New session with reused sequence should re-lock normally; not a stale receipt.
	_, e = processSortLock567(ctx, db, 1, 705, request, 1, "test-session-b")
	ck(e)
	list, e = db.Items(ctx, 1)
	ck(e)
	back, ok := findSlotItem(list, 2, 257)
	if !ok || !bytes.Equal(back.State, old.State) {
		t.Fatal("relock failed exact state restore")
	}
	worn := make([]byte, 8)
	worn[0] = 3
	binary.LittleEndian.PutUint16(worn[1:], 12)
	if _, e = processSortLock567(ctx, db, 1, 705, worn, 2, "test-session-b"); e == nil {
		t.Fatal("worn item lock allowed")
	}
}
