package gamewire

// LatencyEchoCN56 answers the CN latency probe even on the character list.
// The first byte varies between 56.5 and 56.7. Both use the same reply.
// The client's tick is an opaque little-endian counter. Echo it unchanged,
// including through wraparound. Packet framing adds the trailing padding.
func LatencyEchoCN56(request []byte) ([]byte, bool) {
	if len(request) != 8 || request[5] != 0 || request[6] != 0 || request[7] != 0 {
		return nil, false
	}
	return []byte{1, request[1], request[2], request[3], request[4]}, true
}
