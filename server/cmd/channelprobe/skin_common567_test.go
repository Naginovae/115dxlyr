package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSkinCommonNativeOwned567(t *testing.T) {
	le := binary.LittleEndian
	for _, page := range []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9} {
		for _, n := range []int{0, 1, 5, 6, 32, 1007} {
			char := make([]uint32, n)
			for i := range char {
				char[i] = uint32(101010975 + i)
			}
			account := []uint32{1000, 1001}
			width := 8
			if page == 4 {
				account = nil
				width = 4
			}
			p, e := skinOwnedPacket567(page, char, account)
			if e != nil {
				t.Fatal(e)
			}
			b := p.Body
			if b[0] != page || int(le.Uint16(b[1:])) != n || len(b)%8 != 0 {
				t.Fatal(page, n, b)
			}
			at := 3
			for _, id := range char {
				if le.Uint32(b[at:]) != id {
					t.Fatal(page, n, "char read", at)
				}
				if width == 8 && le.Uint32(b[at+4:]) != 0 {
					t.Fatal("expiry")
				}
				at += width
			}
			if int(le.Uint16(b[at:])) != len(account) {
				t.Fatal(page, n, "account count wrong")
			}
			at += 2
			for _, id := range account {
				if le.Uint32(b[at:]) != id || le.Uint32(b[at+4:]) != 0 {
					t.Fatal("account record")
				}
				at += 8
			}
			if len(b)-at < 5 || len(b)-at > 12 || !slices.Equal(b[at:], make([]byte, len(b)-at)) {
				t.Fatal("trailer")
			}
		}
	}
	for _, x := range []struct {
		p    byte
		c, a []uint32
	}{{4, []uint32{1}, []uint32{2}}, {0, []uint32{1}, []uint32{1}}, {0, []uint32{0}, nil}, {0, []uint32{2, 2}, nil}, {11, nil, nil}} {
		if _, e := skinOwnedPacket567(x.p, x.c, x.a); e == nil {
			t.Fatal("invalid ownership accepted", x)
		}
	}
}
func TestSkinCommonNativeSelection567(t *testing.T) {
	le := binary.LittleEndian
	for _, cat := range []uint32{0, 1, 2, 3, 4, 6, 7, 8} {
		w := skinSelectWidth567(cat)
		ids := make([]uint32, w)
		for i := range ids {
			if i%3 != 2 {
				ids[i] = uint32(100 + i)
			}
		}
		var raid []uint32
		if cat == 0 {
			raid = []uint32{470000000, 470000001}
		}
		p, e := skinSelectedPacket567(cat, ids, raid)
		if e != nil {
			t.Fatal(cat, e)
		}
		b := p.Body
		if byte(cat) != b[0] {
			t.Fatal("category")
		}
		at := 1
		if cat == 1 {
			for _, half := range [][]uint32{ids[10:], ids[:10]} {
				count := int(le.Uint16(b[at:]))
				at += 2
				var got []uint32
				for i := 0; i < count; i++ {
					got = append(got, le.Uint32(b[at:]))
					at += 4
				}
				want := slices.DeleteFunc(slices.Clone(half), func(id uint32) bool { return id == 0 })
				if !slices.Equal(got, want) {
					t.Fatal(cat, got, want)
				}
			}
		} else {
			for _, id := range ids {
				if id != le.Uint32(b[at:]) {
					t.Fatal("selected wrong")
				}
				at += 4
			}
			if cat == 0 {
				if len(raid) != int(le.Uint16(b[at:])) {
					t.Fatal("raid count")
				}
				at += 2
				for _, id := range raid {
					if id != le.Uint32(b[at:]) {
						t.Fatal("raid ID")
					}
					at += 4
				}
			}
		}
		if len(b)-at < 5 || len(b)-at > 12 || !slices.Equal(b[at:], make([]byte, len(b)-at)) {
			t.Fatal("trailer")
		}
		req := make([]byte, 88)
		le.PutUint32(req, cat)
		for i, id := range ids {
			le.PutUint32(req[8+i*4:], id)
		}
		r, e := parseSkinSelect567(req)
		if e != nil || r.Category != cat || !slices.Equal(r.IDs[:w], ids) {
			t.Fatal(cat, r, e)
		}
		ack, e := skinSelectAck567(req)
		if e != nil || len(ack.Body) != 96 || ack.Body[0] != 1 || !slices.Equal(ack.Body[1:89], req) {
			t.Fatal(cat, e)
		}
	}
}
func TestSkinCommonRegister567(t *testing.T) {
	le := binary.LittleEndian
	for _, action := range []uint32{169, 198, 199} {
		req := make([]byte, 80)
		le.PutUint16(req, 75)
		le.PutUint32(req[7:], action)
		req[63] = 1
		slot, act, e := parseSkinRegister567(req)
		if e != nil || slot != 75 || act != action {
			t.Fatal(slot, act, e)
		}
		ack, e := skinRegisterAck567(req)
		if e != nil || len(ack.Body) != 16 || ack.Body[0] != 1 || le.Uint16(ack.Body[1:]) != 75 || le.Uint32(ack.Body[4:]) != action || le.Uint32(ack.Body[8:]) != 1 {
			t.Fatal(ack, e)
		}
		req[2] = 1
		if _, _, e := parseSkinRegister567(req); e == nil {
			t.Fatal("foreign source accepted")
		}
	}
}

// Exercise exact real stage56 login ownership and selection captures. The
// new codec must match the already released category0/4 bytes byte-for-byte.
func TestSkinCommonRealLogin567(t *testing.T) {
	dir := os.Getenv("DNF_SKIN_REAL_LOGIN_FIXTURE")
	if dir == "" {
		t.Skip("set DNF_SKIN_REAL_LOGIN_FIXTURE to actual stage56 run-permanent")
	}
	le := binary.LittleEndian
	for _, op := range []string{"1545", "1546"} {
		names, e := filepath.Glob(filepath.Join(dir, "*-id-"+op+".bin"))
		if e != nil {
			t.Fatal(e)
		}
		pages := map[byte]bool{}
		for _, name := range names {
			b, e := os.ReadFile(name)
			if e != nil {
				t.Fatal(e)
			}
			if len(b) == 0 || b[0] != 0 && b[0] != 4 {
				continue
			}
			page := b[0]
			width := 8
			if page == 4 {
				width = 4
			}
			var p entryPacket
			if op == "1545" {
				at := 1
				read := func(width int) []uint32 {
					count := int(le.Uint16(b[at:]))
					at += 2
					ids := make([]uint32, count)
					for i := range ids {
						ids[i] = le.Uint32(b[at:])
						at += width
					}
					return ids
				}
				a, c := read(width), read(8)
				p, e = skinOwnedPacket567(page, a, c)
			} else {
				n := skinSelectWidth567(uint32(page))
				ids := make([]uint32, n)
				at := 1
				for i := range ids {
					ids[i] = le.Uint32(b[at:])
					at += 4
				}
				var raid []uint32
				if page == 0 {
					count := int(le.Uint16(b[at:]))
					at += 2
					for i := 0; i < count; i++ {
						raid = append(raid, le.Uint32(b[at:]))
						at += 4
					}
				}
				p, e = skinSelectedPacket567(uint32(page), ids, raid)
			}
			if e != nil || !slices.Equal(p.Body, b) {
				t.Fatalf("real native fixture mismatch %s: %v", name, e)
			}
			pages[page] = true
		}
		if !pages[0] || !pages[4] {
			t.Fatal("missing actual page0/4 fixtures", op, pages)
		}
	}
}
