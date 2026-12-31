package main

import (
	"encoding/binary"

	"dnflocal/internal/characters"
)

// All ten 388 missions belong to the account. The character list still
// carries the ten slot IDs, each with zero claimed and zero progress.
func sendBandProgress(state characters.LocalBandState, withCharacter bool, send attendanceSender) error {
	const count = 10
	account := make([]byte, 64)
	account[0] = count
	for i, progress := range state.Progress {
		at := 1 + i*6
		account[at] = byte(i)
		if state.Collector[i] != 0 {
			account[at+1] = 1
		}
		binary.LittleEndian.PutUint32(account[at+2:], progress)
	}
	if err := send(0, 1775, account); err != nil {
		return err
	}
	if !withCharacter {
		return nil
	}
	character := make([]byte, 48)
	character[0] = count
	for i := 0; i < count; i++ {
		character[1+4*i] = byte(i)
	}
	return send(0, 1776, character)
}

// Defer N3007 until the player opens the board or collects energy. Its
// initial village and block are both -1 before the first exchange.
func sendBandBoard(state characters.LocalBandState, send attendanceSender) error {
	b := make([]byte, 40)
	put := binary.LittleEndian.PutUint32
	put(b, state.Energy)
	put(b[4:], uint32(state.Village))
	put(b[8:], uint32(state.Block))
	for i, n := range state.Unlocked {
		put(b[12+4*i:], n)
	}
	if state.Entered {
		b[28] = 1
	}
	put(b[29:], ^uint32(0))
	return send(0, 3007, b)
}
