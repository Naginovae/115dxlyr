package main

import "bytes"

// Replaying a delta or a slot exchange would buy the same rank twice or
// undo the move. Receipts are scoped to one character selection.
type skillReceipt struct {
	op, seq      uint16
	request, ack []byte
}

func (s skillReceipt) match(op, seq uint16, b []byte) bool {
	return s.op == op && s.seq == seq && bytes.Equal(s.request, b)
}
func (s *skillReceipt) remember(op, seq uint16, b, ack []byte) {
	*s = skillReceipt{op, seq, bytes.Clone(b), bytes.Clone(ack)}
}
