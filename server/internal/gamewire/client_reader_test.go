package gamewire

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"testing"
	"testing/iotest"
)

func clientReaderFixture(id uint16, size int) []byte {
	data := make([]byte, size)
	data[0] = 1
	binary.LittleEndian.PutUint16(data[1:], id)
	binary.LittleEndian.PutUint32(data[3:], uint32(size))
	for i := 7; i < size; i++ {
		data[i] = byte(i * 43)
	}
	return data
}

func TestClientReaderDeadlineAtEveryOffset(t *testing.T) {
	// Model socket read deadlines without depending on wall clock timing.
	first := clientReaderFixture(1716, 21)
	second := clientReaderFixture(1270, 13)
	for cut := 0; cut < len(first); cut++ {
		var frames ClientReader
		src := io.MultiReader(bytes.NewReader(first[:cut]), iotest.ErrReader(os.ErrDeadlineExceeded))
		if got, err := frames.Read(src); !errors.Is(err, os.ErrDeadlineExceeded) || got.Raw != nil {
			t.Fatalf("offset %d: partial frame %x, error %v", cut, got.Raw, err)
		}
		// Another timer may fire without any new data.
		if _, err := frames.Read(iotest.ErrReader(os.ErrDeadlineExceeded)); !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("offset %d: repeated deadline %v", cut, err)
		}
		rest := io.MultiReader(bytes.NewReader(first[cut:]), bytes.NewReader(second))
		a, err := frames.Read(rest)
		if err != nil || a.Kind != 1 || a.ID != 1716 || !bytes.Equal(a.Raw, first) {
			t.Fatalf("offset %d: first frame %x, error %v", cut, a.Raw, err)
		}
		b, err := frames.Read(rest)
		if err != nil || b.ID != 1270 || !bytes.Equal(b.Raw, second) || !bytes.Equal(a.Raw, first) {
			t.Fatalf("offset %d: adjacent frame %x, error %v", cut, b.Raw, err)
		}
		if _, err := frames.Read(rest); err != io.EOF {
			t.Fatalf("offset %d: expected clean EOF, got %v", cut, err)
		}
	}
}

// TCP can return data and an error together. A deadline after the last
// header byte must preserve that complete header while waiting for the body.
type clientDeadlineByte byte

func (b clientDeadlineByte) Read(p []byte) (int, error) {
	p[0] = byte(b)
	return 1, os.ErrDeadlineExceeded
}

func TestClientReaderBytewiseTimeouts(t *testing.T) {
	raw := clientReaderFixture(160, 37)
	var frames ClientReader
	for i, v := range raw {
		// The header-completing read also requests body data immediately.
		src := io.MultiReader(io.LimitReader(clientDeadlineByte(v), 1), iotest.ErrReader(os.ErrDeadlineExceeded))
		f, err := frames.Read(src)
		if i == len(raw)-1 {
			if err != nil || f.ID != 160 || !bytes.Equal(f.Raw, raw) {
				t.Fatalf("reassembled %x, error %v", f.Raw, err)
			}
		} else if !errors.Is(err, os.ErrDeadlineExceeded) || f.Raw != nil {
			t.Fatalf("byte %d: expected timeout, got %x, %v", i, f.Raw, err)
		}
	}
}

func TestClientReaderValidatesHeaderBeforeAllocation(t *testing.T) {
	for _, tc := range []struct {
		kind byte
		size uint32
	}{{2, 13}, {255, 21}, {1, 0}, {1, 12}, {1, 1<<20 + 1}, {1, ^uint32(0)}} {
		var frames ClientReader
		header := clientReaderFixture(1716, 13)
		header[0] = tc.kind
		binary.LittleEndian.PutUint32(header[3:], tc.size)
		src := bytes.NewReader(append(header, 0x7f))
		f, err := frames.Read(src)
		if err == nil || f.Raw != nil || src.Len() != 1 || frames.raw != nil {
			t.Fatalf("invalid header accepted or body consumed: %+v, %v", tc, err)
		}
	}
	for _, size := range []int{13, 1 << 20} {
		var frames ClientReader
		raw := clientReaderFixture(1270, size)
		raw[0] = 0
		f, err := frames.Read(bytes.NewReader(raw))
		if err != nil || f.Kind != 0 || !bytes.Equal(raw, f.Raw) {
			t.Fatalf("valid boundary %d: %v", size, err)
		}
	}
}

func TestClientReaderTruncatedAfterDeadline(t *testing.T) {
	raw := clientReaderFixture(1716, 21)
	for _, cut := range []int{1, 12, 13, 14, 20} {
		var frames ClientReader
		_, err := frames.Read(io.MultiReader(bytes.NewReader(raw[:cut]), iotest.ErrReader(os.ErrDeadlineExceeded)))
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("offset %d: %v", cut, err)
		}
		if f, err := frames.Read(bytes.NewReader(nil)); err != io.ErrUnexpectedEOF || f.Raw != nil || frames.raw != nil {
			t.Fatalf("offset %d: truncation %x, %v", cut, f.Raw, err)
		}
	}
}
