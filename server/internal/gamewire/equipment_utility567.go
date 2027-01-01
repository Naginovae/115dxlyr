package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

type UtilityAddress567 struct {
	Space    byte
	Slot     int16
	Template uint32
}
type InheritPair567 struct {
	Index   int
	A, B    UtilityAddress567
	Payment uint32
}

func DecodeInheritance567(body []byte) ([]InheritPair567, error) {
	if len(body) != 528 || len(bytes.Trim(body[524:], "\x00")) != 0 || body[1] != 0 {
		return nil, fmt.Errorf("unsupported inheritance extent/mode")
	}
	var out []InheritPair567
	for i := 0; i < 14; i++ {
		row := body[2+37*i : 2+37*(i+1)]
		a, b := binary.LittleEndian.Uint32(row[2:]), binary.LittleEndian.Uint32(row[20:])
		if a == 0 && b == 0 {
			continue
		}
		if a == 0 || b == 0 || row[26] != 0 {
			return nil, fmt.Errorf("invalid pair or variant")
		}
		p := InheritPair567{Index: i, A: UtilityAddress567{row[31], int16(binary.LittleEndian.Uint16(row)), a}, B: UtilityAddress567{row[32], int16(binary.LittleEndian.Uint16(row[18:])), b}, Payment: binary.LittleEndian.Uint32(row[27:])}
		for _, x := range []UtilityAddress567{p.A, p.B} {
			if (x.Space != 0 && x.Space != 3) || x.Slot < 0 || x.Template > 2147483647 {
				return nil, fmt.Errorf("invalid inheritance address")
			}
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty inheritance")
	}
	return out, nil
}
func EncodeInheritance567(pairs []InheritPair567) []byte {
	out := make([]byte, 104)
	out[0] = 1
	for i := 0; i < 14; i++ {
		r := out[6+7*i:]
		binary.LittleEndian.PutUint16(r, 65535)
		r[6] = 50
	}
	for _, p := range pairs {
		r := out[6+7*p.Index:]
		binary.LittleEndian.PutUint16(r, uint16(p.B.Slot))
		binary.LittleEndian.PutUint32(r[2:], p.B.Template)
		r[6] = p.B.Space
	}
	return out
}

type RepairRequest567 struct {
	Target, Coupon UtilityAddress567
	Excluded       []UtilityAddress567
	Quick          bool
}

func DecodeCouponRepair567(body []byte) (RepairRequest567, error) {
	var r RepairRequest567
	if len(body) < 11 {
		return r, fmt.Errorf("missing repair request")
	}
	n := int(body[10])
	length := 11 + 3*n
	if len(body) < length || len(body) > (length+15)&^15+16 {
		return r, fmt.Errorf("invalid repair extent")
	}
	r.Target = UtilityAddress567{Space: body[0], Slot: int16(binary.LittleEndian.Uint16(body[1:]))}
	r.Coupon = UtilityAddress567{Space: body[3], Slot: int16(binary.LittleEndian.Uint16(body[4:]))}
	// Only verified coupon repair; ordinary gold pricing fields are absent.
	if binary.LittleEndian.Uint16(body[6:]) != 0 || r.Coupon.Space != 0 || r.Coupon.Slot < 3 || r.Target.Slot < 0 || (r.Target.Space != 0 && r.Target.Space != 3) || r.Target.Space == 0 && r.Target.Slot < 3 {
		return r, fmt.Errorf("unsupported repair mode or target")
	}
	r.Quick = body[8] != 0
	for i := 0; i < n; i++ {
		x := body[11+3*i:]
		r.Excluded = append(r.Excluded, UtilityAddress567{Space: x[0], Slot: int16(binary.LittleEndian.Uint16(x[1:]))})
	}
	return r, nil
}
func EncodeCouponRepair567(gold uint32, r RepairRequest567) []byte {
	n := len(r.Excluded)
	out := make([]byte, (15+3*n+15)&^15)
	out[0] = 1
	binary.LittleEndian.PutUint32(out[1:], gold)
	out[5] = r.Target.Space
	binary.LittleEndian.PutUint16(out[6:], uint16(r.Target.Slot))
	out[11] = r.Coupon.Space
	binary.LittleEndian.PutUint16(out[12:], uint16(r.Coupon.Slot))
	out[14] = byte(n)
	for i, x := range r.Excluded {
		out[15+3*i] = x.Space
		binary.LittleEndian.PutUint16(out[16+3*i:], uint16(x.Slot))
	}
	return out
}
