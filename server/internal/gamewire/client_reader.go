package gamewire

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
)

// ClientReader reads one connection's frames. Its zero value is ready to
// use. A socket deadline can expire midway through either the header or
// the body. Return that timeout to the session timer, then continue from
// the exact byte offset on the next Read. Other errors end the session.
type ClientReader struct {
	header [13]byte
	raw    []byte
	n      int // bytes already read, including the header
}

func (r *ClientReader) Read(src io.Reader) (ClientFrame, error) {
	if r.raw == nil {
		n, err := io.ReadFull(src, r.header[r.n:])
		r.n += n
		if err != nil {
			return ClientFrame{}, r.interrupted(err)
		}
		size := binary.LittleEndian.Uint32(r.header[3:])
		if r.header[0] > 1 || size < uint32(len(r.header)) || size > 1<<20 {
			*r = ClientReader{}
			return ClientFrame{}, errors.New("invalid game header")
		}
		r.raw = make([]byte, size)
		copy(r.raw, r.header[:])
	}
	n, err := io.ReadFull(src, r.raw[r.n:])
	r.n += n
	if err != nil {
		return ClientFrame{}, r.interrupted(err)
	}
	raw := r.raw
	*r = ClientReader{}
	return ClientFrame{Kind: raw[0], ID: binary.LittleEndian.Uint16(raw[1:]), Raw: raw}, nil
}

func (r *ClientReader) interrupted(err error) error {
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		return err
	}
	if err == io.EOF && r.n > 0 {
		err = io.ErrUnexpectedEOF
	}
	*r = ClientReader{}
	return err
}
