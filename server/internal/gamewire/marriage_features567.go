package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"math"
)

type WeddingRequest567 struct {
	Target                 uint32
	Kind, Minute, Response byte
}

func zeroWedding567(p []byte) bool {
	for _, v := range p {
		if v != 0 {
			return false
		}
	}
	return true
}

// 12/28 old user source captured C1026 prefix at @1/@5; never reinterpret
// destination or cost fields from the unrelated core direct marriage path.
func IsWeddingReservation567(op uint16, b []byte) bool {
	return (op == 1026 || op == 1027) && (len(b) >= 6 && b[5] == 2 || len(b) >= 5 && b[4] == 2)
}
func DecodeWeddingReservation567(op uint16, p []byte) (WeddingRequest567, error) {
	var r WeddingRequest567
	if op == 1026 {
		if len(p) != 8 && len(p) != 16 || !zeroWedding567(p[8:]) {
			return r, fmt.Errorf("unsupported ceremony offer extent")
		}
	} else if op == 1027 {
		if len(p) != 16 || !zeroWedding567(p[9:]) {
			return r, fmt.Errorf("unsupported ceremony response extent")
		}
		r.Response = p[8]
		if r.Response > 1 {
			return r, fmt.Errorf("unsupported ceremony response")
		}
	} else {
		return r, fmt.Errorf("unsupported ceremony command")
	}
	if p[0] != 0 || p[5] != 2 {
		return r, fmt.Errorf("unknown ceremony request prefix")
	}
	r.Target = binary.LittleEndian.Uint32(p[1:])
	r.Kind, r.Minute = p[6], p[7]
	if r.Target == 0 || r.Target > 65534 || r.Kind > 2 || r.Minute > 2 {
		return r, fmt.Errorf("invalid reservation target/type/time")
	}
	return r, nil
}
func WeddingInvitation567(target uint32, r WeddingRequest567) []byte {
	b := make([]byte, 11)
	binary.LittleEndian.PutUint32(b[4:], target)
	b[8], b[9], b[10] = 2, r.Kind, r.Minute
	return b
}
func WeddingCeremonyInfo567(r characters.MarriageRelation, b characters.WeddingBooking567) []byte {
	// Existing V7 core uses the 15-byte semantic prefix (old 128B S991 had
	// the same fields and padding). Only state2 when the booking is real.
	if b.State == 1 {
		r.State = 2
	}
	return MarriageInfo(r)
}
func WeddingReservationNotify567(r characters.MarriageRelation, b characters.WeddingBooking567, first, second characters.Role, remaining uint16) ([]byte, error) {
	if b.Couple != r.ID || b.State != 1 || b.StartAt < 0 || b.StartAt > math.MaxUint32 || b.Hall < 6 || b.Hall > 35 || b.Channel == 0 || first.ID != b.Proposer || r.Partner(first.ID) != second.ID {
		return nil, fmt.Errorf("invalid wedding reservation")
	}
	out := make([]byte, 79)
	binary.LittleEndian.PutUint32(out, MarriageContext(r))
	binary.LittleEndian.PutUint32(out[4:], b.Hall)
	binary.LittleEndian.PutUint32(out[8:], uint32(b.StartAt))
	binary.LittleEndian.PutUint32(out[12:], b.Channel)
	out[16] = b.Kind
	x, e := characters.EncodeName(first.Name)
	if e != nil || len(x) > 29 {
		return nil, fmt.Errorf("invalid ceremony name")
	}
	y, e := characters.EncodeName(second.Name)
	if e != nil || len(y) > 29 {
		return nil, fmt.Errorf("invalid ceremony name")
	}
	copy(out[17:47], x)
	copy(out[47:77], y)
	binary.LittleEndian.PutUint16(out[77:], remaining)
	return out, nil
}
func WeddingBeginNotify567(r characters.MarriageRelation, b characters.WeddingBooking567, first, second characters.Role) ([]byte, error) {
	if b.State != 2 || r.State != 4 || b.Couple != r.ID || first.ID != b.Proposer || r.Partner(first.ID) != second.ID {
		return nil, fmt.Errorf("invalid completed ceremony")
	}
	out := make([]byte, 68)
	binary.LittleEndian.PutUint32(out, MarriageContext(r))
	binary.LittleEndian.PutUint32(out[4:], b.Hall)
	x, e := characters.EncodeName(first.Name)
	if e != nil || len(x) > 29 {
		return nil, fmt.Errorf("invalid ceremony name")
	}
	y, e := characters.EncodeName(second.Name)
	if e != nil || len(y) > 29 {
		return nil, fmt.Errorf("invalid ceremony name")
	}
	copy(out[8:38], x)
	copy(out[38:68], y)
	return out, nil
}
func WeddingCapsuleNotify567(v characters.WeddingCapsule567, gift bool) []byte {
	b := make([]byte, 7)
	binary.LittleEndian.PutUint32(b, v.Gauge)
	b[4] = byte(min(v.Owned, 255))
	b[5] = byte(min(v.Pending, 255))
	if gift {
		b[6] = 1
	}
	return b
}
func WeddingCapsuleAck567(op uint16, v characters.WeddingCapsule567) []byte {
	switch op {
	case 1046:
		b := MarriageResult(0)
		b = binary.LittleEndian.AppendUint32(b, v.Gauge)
		return append(b, byte(min(v.Owned, 255)))
	case 1047:
		return MarriageResult(0, byte(min(v.Owned, 255)))
	case 1048:
		return MarriageResult(0, byte(min(v.Pending, 255)))
	}
	return MarriageResult(-3)
}

// Historical feature handlers ignored request payload; accept only the
// conservative empty/zero padded subset, never guess nonzero current fields.
func WeddingFeatureRequest567(b []byte) bool {
	return (len(b) == 0 || len(b) == 8 || len(b) == 16) && zeroWedding567(b)
}
func WeddingPartnerQuote567(code int32, channel uint16, partner uint32, p characters.Position) []byte {
	b := make([]byte, 23)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:], uint32(code))
	binary.LittleEndian.PutUint16(b[5:], channel)
	binary.LittleEndian.PutUint32(b[7:], partner)
	binary.LittleEndian.PutUint32(b[11:], p.Town)
	binary.LittleEndian.PutUint32(b[15:], p.Area)
	binary.LittleEndian.PutUint16(b[19:], p.X)
	binary.LittleEndian.PutUint16(b[21:], p.Y)
	return b
}
