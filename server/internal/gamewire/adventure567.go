package gamewire

import (
	"encoding/binary"
	"fmt"
	"sort"

	"dnflocal/internal/characters"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// Native 56.7.15 C1395: reader registered at 0x14143ad10.
// Mode 0/1 overview opens window 0x239 for a matching local identity;
// mode 2 supplies the independent 100*52 roster and 100*3 attained list.
func DecodeAdventureInfo567(p []byte) (AdventureInfoRequest, error) {
	var out AdventureInfoRequest
	if len(p) != 16 {
		return out, fmt.Errorf("invalid 567 explorer request length")
	}
	id := binary.LittleEndian.Uint16(p)
	mode := binary.LittleEndian.Uint32(p[2:])
	if id == 0 || mode > 2 {
		return out, fmt.Errorf("invalid 567 explorer role/mode")
	}
	for _, v := range p[6:] {
		if v != 0 {
			return out, fmt.Errorf("invalid 567 explorer padding")
		}
	}
	return AdventureInfoRequest{RoleID: int64(id), Mode: byte(mode), Version: "567"}, nil
}

func adventureIdentity567(req AdventureInfoRequest, server byte, channel uint32) ([]byte, error) {
	if req.RoleID < 1 || req.RoleID > 65535 || req.Mode > 2 {
		return nil, fmt.Errorf("invalid adventure identity")
	}
	b := binary.LittleEndian.AppendUint32([]byte{1}, uint32(req.Mode))
	b = append(b, server)
	b = binary.LittleEndian.AppendUint32(b, channel)
	return binary.LittleEndian.AppendUint16(b, uint16(req.RoleID)), nil
}

func AdventureOverview567(req AdventureInfoRequest, server byte, channel uint32, s characters.ExplorerOverview567) ([]byte, error) {
	if req.Mode > 1 || s.Wallet.Level == 0 || s.Characters == 0 || s.Characters > 100 || len(s.Wallet.Name) > 16 || len(s.Purchases) > 1024 {
		return nil, fmt.Errorf("invalid 567 explorer overview")
	}
	b, err := adventureIdentity567(req, server, channel)
	if err != nil {
		return nil, err
	}
	// Native new 0x241c data record is zero-initialized at 0x14143d6f0;
	// old source's actual level, exp, count, wallet and purchases occupy
	// the unchanged 0x2070 prefix. New 100x8 auxiliary records default -1,0.
	raw := make([]byte, 0x241c)
	binary.LittleEndian.PutUint32(raw, s.Wallet.Level)
	binary.LittleEndian.PutUint64(raw[8:], s.Wallet.Experience)
	binary.LittleEndian.PutUint16(raw[68:], s.Characters)
	for _, w := range s.Wallet.Wallets {
		if w.Shop > 4 {
			return nil, fmt.Errorf("unknown explorer shop %d", w.Shop)
		}
		binary.LittleEndian.PutUint32(raw[72+8*int(w.Shop):], w.Points)
		binary.LittleEndian.PutUint32(raw[76+8*int(w.Shop):], w.Remainder)
	}
	ids := make([]uint32, 0, len(s.Purchases))
	for id := range s.Purchases {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for i, id := range ids {
		binary.LittleEndian.PutUint32(raw[112+i*8:], id)
		binary.LittleEndian.PutUint32(raw[116+i*8:], s.Purchases[id])
	}
	for i := 0; i < 100; i++ {
		binary.LittleEndian.PutUint32(raw[0x20f0+i*8:], ^uint32(0))
	}
	b = binary.LittleEndian.AppendUint32(b, s.CreatedDate)
	b = append(b, 0, 0, 0, 0)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(raw)))
	b = append(b, raw...)
	b = binary.LittleEndian.AppendUint32(b, uint32(len(s.Wallet.Name)))
	b = append(b, s.Wallet.Name...)
	// 0x141443ac6/0x141443d4a reader: u16 list count, u32, u16, u8,
	// length-prefixed auxiliary name, u32 count of pairs.
	b = append(b, make([]byte, 17)...)
	return b, nil
}

func AdventureRoster567(req AdventureInfoRequest, server byte, channel uint32, s characters.ExplorerRoster) ([]byte, error) {
	if req.Mode != 2 || len(s.Registered) > 100 || len(s.Attained) > 100 {
		return nil, fmt.Errorf("invalid 567 explorer roster")
	}
	b, err := adventureIdentity567(req, server, channel)
	if err != nil {
		return nil, err
	}
	raw := make([]byte, 5500)
	for i, r := range s.Registered {
		row, err := explorerCharacter567(server, r)
		if err != nil {
			return nil, err
		}
		copy(raw[i*52:], row)
	}
	for i, c := range s.Attained {
		copy(raw[5200+i*3:], []byte{c.Job, c.Growth, c.Awakening})
	}
	b = binary.LittleEndian.AppendUint32(b, uint32(len(raw)))
	// Native 0x14143ae7a calls 0x1403867e0 after the roster blob. Both local and
	// remote branches consume u32 count,u32 count,u32,u16,float32 even when empty.
	// Stage42 C217 explicitly named 1395 when this 18-byte tail was absent.
	b = append(b, raw...)
	return append(b, make([]byte, 18)...), nil
}

// DecodeExplorerPurchase567 follows the old server's C1406 request shape.
// The enabled candidate still needs validation with the current client.
func DecodeExplorerPurchase567(p []byte) (shop byte, item, count uint32, err error) {
	if len(p) != 9 && len(p) != 16 {
		return 0, 0, 0, fmt.Errorf("invalid explorer purchase length")
	}
	for _, v := range p[9:] {
		if v != 0 {
			return 0, 0, 0, fmt.Errorf("invalid explorer purchase padding")
		}
	}
	shop = p[0]
	item = binary.LittleEndian.Uint32(p[1:])
	count = binary.LittleEndian.Uint32(p[5:])
	if shop > 4 || item == 0 || item > 0x7fffffff || count == 0 || count > 0x7fffffff {
		return 0, 0, 0, fmt.Errorf("invalid explorer purchase fields")
	}
	return shop, item, count, nil
}

func explorerCharacter567(server byte, r characters.Role) ([]byte, error) {
	if r.ID <= 0 || r.ID > int64(^uint32(0)) {
		return nil, fmt.Errorf("invalid explorer character")
	}
	name, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(r.Name))
	if err != nil {
		return nil, err
	}
	if len(name) > 29 {
		return nil, fmt.Errorf("explorer character name too long")
	}
	row := make([]byte, 52)
	row[0], row[1] = r.Profession, r.Growth
	binary.LittleEndian.PutUint32(row[4:], uint32(r.ID))
	binary.LittleEndian.PutUint32(row[8:], uint32(r.ID))
	copy(row[12:42], name)
	row[42] = server
	binary.LittleEndian.PutUint16(row[44:], uint16(r.Awakening))
	binary.LittleEndian.PutUint32(row[48:], uint32(r.Level))
	return row, nil
}

// DecodeExplorerRosterAction567 ports the old registration request layouts.
// The preview flag is required until the 56.7.15 client accepts the replies.
func DecodeExplorerRosterAction567(command uint16, body []byte, server byte) (characters.ExplorerClass, int64, error) {
	var class characters.ExplorerClass
	var target int64
	size := 2
	switch command {
	case 1468, 1470:
		if len(body) != 2 && len(body) != 8 && len(body) != 16 {
			return class, 0, fmt.Errorf("invalid explorer class request length")
		}
	case 1469:
		if (len(body) != 7 && len(body) != 8) || body[0] != server {
			return class, 0, fmt.Errorf("invalid explorer registration server or length")
		}
		target = int64(binary.LittleEndian.Uint32(body[1:5]))
		if target == 0 {
			return class, 0, fmt.Errorf("invalid explorer registration target")
		}
		size = 7
	default:
		return class, 0, fmt.Errorf("unknown explorer roster command")
	}
	for _, value := range body[size:] {
		if value != 0 {
			return class, 0, fmt.Errorf("invalid explorer roster padding")
		}
	}
	class.Job = body[size-2]
	packed := body[size-1]
	class.Growth, class.Awakening = packed&0xf, (packed>>4)&7
	if packed&0x80 != 0 || command != 1468 && (class.Awakening != 2 || class.Growth == 0) {
		return class, 0, fmt.Errorf("invalid explorer class")
	}
	return class, target, nil
}

func ExplorerCandidatesReply567(server byte, roles []characters.Role) ([]byte, error) {
	if len(roles) > 255 {
		return nil, fmt.Errorf("too many explorer candidates")
	}
	b := []byte{1, 1, server, byte(len(roles))}
	for _, role := range roles {
		row, err := explorerCharacter567(server, role)
		if err != nil {
			return nil, err
		}
		b = append(b, row...)
	}
	return b, nil
}

func ExplorerRegistrationReply567(server byte, role characters.Role) ([]byte, error) {
	row, err := explorerCharacter567(server, role)
	if err != nil {
		return nil, err
	}
	return append(binary.LittleEndian.AppendUint32([]byte{1}, uint32(len(row))), row...), nil
}
