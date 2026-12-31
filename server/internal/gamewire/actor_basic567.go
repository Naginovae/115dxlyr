package gamewire

import (
	"encoding/binary"
	"fmt"
)

// ActorBasic567 expands the single-actor NOTI2 mode 0 body after namespace,
// equipment and creature edits. The 56.7 client reads 182 bytes instead of
// 178 before the actor ID. The extra field has no known value yet.
func ActorBasic567(body []byte) ([]byte, error) {
	const actorOffset = 5 + 178
	if !IsEntry565ActorBasic(body) {
		return nil, fmt.Errorf("actor_basic567: invalid source envelope")
	}
	actor := binary.LittleEndian.Uint16(body[actorOffset:])
	if actor == 0 || actor == 0xffff {
		return nil, fmt.Errorf("actor_basic567: invalid source actor")
	}
	out := make([]byte, len(body)+4)
	copy(out, body[:actorOffset])
	copy(out[actorOffset+4:], body[actorOffset:])
	return out, nil
}
