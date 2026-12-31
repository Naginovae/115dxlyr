package gamewire

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/hex"
	"io"
	"strings"
	"testing"
)

func TestOrderResultCN(t *testing.T) {
	body := OrderClearReward(8, 1)
	if len(body) != 373 || binary.LittleEndian.Uint32(body[119:]) != 8 || binary.LittleEndian.Uint32(body[131:]) != 1 || binary.LittleEndian.Uint32(body[206:]) != 9 || body[139] != 1 || binary.LittleEndian.Uint32(body[144:]) != 0 {
		t.Fatal("invalid order result")
	}
	data, packed, err := PackNotificationCN(0, 35, body)
	if err != nil || !packed {
		t.Fatal(err)
	}
	frame := PackedNotificationFrameCN(35, data)
	if binary.LittleEndian.Uint16(frame[1:]) != 35 || frame[15] != 1 {
		t.Fatal("wrong notification")
	}
	reader, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if raw, err := io.ReadAll(reader); err != nil || !bytes.Equal(raw, body) {
		t.Fatal("incorrect compressed result")
	}
	if _, packed, _ := PackNotificationCN(0, 35, TutorialZeroClearReward()); packed {
		t.Fatal("compressed tutorial")
	}
	checkOrderWire(t, OrderPickupAck(), "01b2ce8d59400000")
	if b := OrderPickupNotice(8192, 2, 123); len(b) != 24 || binary.LittleEndian.Uint16(b[16:]) != 123 {
		t.Fatal("invalid pickup")
	}
	if b := OrderPlayResult(214, 20266); len(b) != 40 || binary.LittleEndian.Uint16(b[9:]) != 214 || binary.LittleEndian.Uint32(b[1:]) != 20266 {
		t.Fatal("wrong N34")
	}
}

func checkOrderWire(t *testing.T, b []byte, encoded string) {
	t.Helper()
	if got := hex.EncodeToString(b); got != encoded {
		t.Fatalf("got %s, want %s", got, encoded)
	}
}

func TestOrderSettlementReplies(t *testing.T) {
	for cmd, want := range map[uint16]string{
		69: "01b2ce8d59400000",
		70: "010100ffffffffffffffffffffffffffffd991e65d4100000000000000000000",
		71: "0100ff0000ffff0000ffff0000ffff0000ffff0000ffff0000ffff0000ffff00009ba436623d0000",
	} {
		checkOrderWire(t, OrderCardAck(cmd), want)
	}
	for option, want := range map[byte]string{
		0: "010100047687c3380000000000000000",
		1: "010101cc298ee2340000000000000000",
		2: "010102c52024763f0000000000000000",
		3: "010203c52024763f0000000000000000",
		5: "01010500000000000000000000000000",
	} {
		checkOrderWire(t, OrderNavigation(option), want)
	}
	if OrderNavigation(4) != nil || OrderNavigation(255) != nil || OrderCardAck(72) != nil {
		t.Fatal("unsupported option acknowledged")
	}
}

func TestOrderGateAndCrossing(t *testing.T) {
	checkOrderWire(t, OrderGateArea(2, 241, 148, 277), "0200f1000000ff000000940015010503670ac48d3b0000000000000000000000")
	checkOrderWire(t, OrderGateNotice(), "003e745e7a4000000000000000000000")
	checkOrderWire(t, OrderGateSelection(), "00000001000000000000000000000000000000000001000000000001000000000000000000000000000001000000c6314a4c3e0000000000")
	checkOrderWire(t, OrderReentrySelection(), "0001c301000000000000000000000000000000000015000000000001000000000000000000000000000001000000d0ca0d7a3c0000000000")
	checkOrderWire(t, OrderReentryState(), "0001000000000100000000000000000000000000000000000000")
	b := make([]byte, 48)
	b[0], b[33] = 0xfe, 1
	for _, id := range []uint32{100005014, 100005067, 100005068} {
		for _, request := range []uint32{0, id} {
			binary.LittleEndian.PutUint32(b[1:], request)
			if err := OrderCrossing(b, id); err != nil {
				t.Fatal(err)
			}
		}
	}
	if OrderCrossing(b, 100005014) == nil {
		t.Fatal("cross-dungeon request accepted")
	}
	binary.LittleEndian.PutUint32(b[1:], 0)
	if OrderCrossing(b, 0) == nil || OrderCrossing(b, 1234) == nil {
		t.Fatal("unrelated previous room accepted")
	}
	for _, invalid := range [][]byte{nil, b[:47], append(b, 0), make([]byte, 48)} {
		if OrderCrossing(invalid, 100005014) == nil {
			t.Fatal("bad crossing body accepted")
		}
	}
}

func TestOrderAbyssNotifications(t *testing.T) {
	checkOrderWire(t, OrderAbyssState(false), strings.Repeat("00", 69))
	checkOrderWire(t, OrderAbyssState(true), strings.Repeat("00", 68)+"01")
	checkOrderWire(t, OrderAbyssCounter(), "000000000000000000000000000000000a000000")
	checkOrderWire(t, OrderAbyssGrade(40, 71), "2800000047000000")
	checkOrderWire(t, OrderBoundaryReward(45, 70, 4), "040000002d00000046000000")
	for _, grade := range []int{40, 41, 42, 43, 44, 45, 70, 71} {
		if len(OrderAbyssGrade(grade, grade)) != 8 {
			t.Fatal("rejected grade", grade)
		}
	}
	for _, grade := range []int{-1, 0, 39, 46, 69, 72} {
		if OrderAbyssGrade(grade, 71) != nil || OrderBoundaryReward(40, grade, 0) != nil {
			t.Fatal("accepted grade", grade)
		}
	}
}

func TestOrderSettlementText(t *testing.T) {
	notice, err := OrderNotice("终末之启示")
	if err != nil {
		t.Fatal(err)
	}
	checkOrderWire(t, notice, "000a000000d6d5c4a9d6aec6f4cabe")
	if _, err = OrderNotice("1\x002"); err == nil {
		t.Fatal("embedded NUL accepted")
	}
	short, err := OrderSettlementName("214")
	if err != nil {
		t.Fatal(err)
	}
	checkOrderWire(t, short, "03000000323134000000000000000000")
	for _, tc := range []struct {
		name string
		n    byte
	}{
		{"12345678901234中", 16},
		{"123456789012345中", 15},
		{"12345678901234567", 16},
	} {
		b, err := OrderSettlementName(tc.name)
		if err != nil || len(b) != 24 || b[0] != tc.n || !bytes.Equal(b[4+tc.n:], make([]byte, 20-tc.n)) {
			t.Fatalf("invalid N1363 for %q: %x, %v", tc.name, b, err)
		}
	}
	if _, err = OrderSettlementName("测试🙂"); err == nil {
		t.Fatal("unsupported name encoding accepted")
	}
}
