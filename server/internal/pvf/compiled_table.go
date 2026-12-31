package pvf

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

const compiledPrefix = "compiled-table-raw-v1:"

type CompiledTable struct {
	Path, SHA256 string
	Bytes        int
	Header       [9]uint32
	Records      []CompiledRecord
	Columns      []CompiledReference
}

type CompiledRecord struct {
	Index, Offset int
	Name          string
	Flags         uint32
	Parent        int // -1 for a root
	Cells         []CompiledCell
	References    []CompiledReference
}

type CompiledReference struct {
	Name    string
	Records []int
}

// Type selects Text (1), Index and Text (2), Byte (3), Number (4/5),
// or an uninterpreted five-byte payload (6/7).
type CompiledCell struct {
	Type, Index uint32
	Text        string
	Byte        byte
	Number      float64
	Opaque      [5]byte
}

// CachedCompiledTable reads a raw, checksummed table from an offline catalog.
// It never consults a client archive or treats the table as a script.
func (a *Archive) CachedCompiledTable(path string) (CompiledTable, error) {
	path = strings.ToLower(normalizePath(path))
	if a == nil || a.scripts == nil || !strings.HasSuffix(path, ".ctp") || strings.HasPrefix(path, "../") {
		return CompiledTable{}, fmt.Errorf("expected a script cache and CTP path")
	}
	var raw, digest []byte
	err := a.scripts.db.QueryRow("SELECT payload,sha256 FROM artifacts WHERE name=?", compiledPrefix+path).Scan(&raw, &digest)
	if err == sql.ErrNoRows {
		return CompiledTable{}, fmt.Errorf("%w: %q", ErrFileNotFound, path)
	}
	if err != nil {
		return CompiledTable{}, err
	}
	hash := sha256.Sum256(raw)
	if !bytes.Equal(hash[:], digest) {
		return CompiledTable{}, fmt.Errorf("%w: CTP %q checksum mismatch", ErrInvalidArchive, path)
	}
	table, err := decodeCompiledTable(raw)
	if err != nil {
		return CompiledTable{}, fmt.Errorf("%w: CTP %q: %v", ErrInvalidArchive, path, err)
	}
	table.Path, table.SHA256 = path, hex.EncodeToString(hash[:])
	return table, nil
}

type compiledReader struct {
	data    []byte
	pool    string
	records int
	err     error
}

func (r *compiledReader) take(n int) []byte {
	if len(r.data) < n || r.err != nil {
		if r.err == nil {
			r.err = fmt.Errorf("truncated stream")
		}
		return make([]byte, n)
	}
	v := r.data[:n]
	r.data = r.data[n:]
	return v
}
func (r *compiledReader) u32() uint32 { return binary.LittleEndian.Uint32(r.take(4)) }
func (r *compiledReader) u64() uint64 { return binary.LittleEndian.Uint64(r.take(8)) }
func (r *compiledReader) count(width int) int {
	n := r.u64()
	if n > uint64(len(r.data)/width) {
		r.err = fmt.Errorf("impossible count %d", n)
		return 0
	}
	return int(n)
}
func (r *compiledReader) name() string {
	a, b := r.u64(), r.u64()
	if a > b {
		a, b = b, a
	}
	if b > uint64(len(r.pool)) || !utf8.ValidString(r.pool[a:b]) {
		r.err = fmt.Errorf("invalid string range %d..%d", a, b)
		return ""
	}
	return r.pool[a:b]
}
func (r *compiledReader) reference() CompiledReference {
	ref := CompiledReference{Name: r.name(), Records: make([]int, r.count(8))}
	for i := range ref.Records {
		id := r.u64()
		if id >= uint64(r.records) {
			r.err = fmt.Errorf("record reference %d out of range", id)
			break
		}
		ref.Records[i] = int(id)
	}
	return ref
}
func (r *compiledReader) cell() CompiledCell {
	c := CompiledCell{Type: r.u32()}
	switch c.Type {
	case 0: // empty
	case 1:
		c.Text = r.name()
	case 2:
		c.Index, c.Text = r.u32(), r.name()
	case 3:
		c.Byte = r.take(1)[0]
	case 4, 5:
		c.Number = math.Float64frombits(r.u64())
		if math.IsNaN(c.Number) || math.IsInf(c.Number, 0) {
			r.err = fmt.Errorf("non-finite cell")
		}
	case 6, 7:
		copy(c.Opaque[:], r.take(5))
	default:
		r.err = fmt.Errorf("unsupported cell type %d", c.Type)
	}
	return c
}

func decodeCompiledTable(raw []byte) (CompiledTable, error) {
	var t CompiledTable
	if len(raw) < 36 {
		return t, fmt.Errorf("short header")
	}
	t.Bytes = len(raw)
	for i := range t.Header {
		t.Header[i] = binary.LittleEndian.Uint32(raw[4*i:])
	}
	end, trailer := uint64(t.Header[5])+4, uint64(t.Header[7])+4
	if t.Header[0] != 1 || end < 36 || trailer < end || trailer >= uint64(len(raw)) || uint64(t.Header[1]) > (end-36)/44 {
		return CompiledTable{}, fmt.Errorf("invalid table header")
	}
	pool := bytes.TrimLeft(raw[trailer:], "\x00")
	if len(pool) == 0 || pool[0] != '[' {
		return CompiledTable{}, fmt.Errorf("missing string pool")
	}
	r := compiledReader{data: raw[36:end], pool: string(pool), records: int(t.Header[1])}
	t.Records = make([]CompiledRecord, r.records)
	for i := range t.Records {
		rec := &t.Records[i]
		rec.Index, rec.Offset = i, int(end)-len(r.data)
		rec.Name, rec.Flags = r.name(), r.u32()
		parent := int64(r.u64())
		if parent < -1 || parent >= int64(r.records) {
			return CompiledTable{}, fmt.Errorf("invalid parent %d", parent)
		}
		rec.Parent = int(parent)
		cells, refs := r.count(4), r.count(24)
		if r.err != nil {
			return CompiledTable{}, r.err
		}
		rec.Cells = make([]CompiledCell, cells)
		for j := range rec.Cells {
			rec.Cells[j] = r.cell()
			if r.err != nil {
				return CompiledTable{}, fmt.Errorf("record %d cell %d: %w", i, j, r.err)
			}
		}
		for range refs {
			ref := r.reference()
			if r.err != nil {
				return CompiledTable{}, r.err
			}
			rec.References = append(rec.References, ref)
		}
	}
	if len(r.data) != 0 {
		return CompiledTable{}, fmt.Errorf("extra record data")
	}
	r.data = raw[end:trailer]
	for len(bytes.TrimLeft(r.data, "\x00")) > 0 {
		ref := r.reference()
		if r.err != nil {
			return CompiledTable{}, r.err
		}
		t.Columns = append(t.Columns, ref)
	}
	return t, nil
}
