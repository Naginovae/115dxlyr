package channel

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// WithLocalChannelTypes expands the single-room local directory using the
// channel script actually sent in msg10. Keep the default room first so its
// listener and the launcher's configured address stay unchanged. Call before
// WithDirectoryPortBase, which creates the per-record listener identities.
//
// Only request types for which the server has a landing and an admission
// policy. If several script rows share a type, one local room suffices.
func (c Config) WithLocalChannelTypes(types ...uint32) (Config, error) {
	if len(types) == 0 {
		return c, nil
	}
	le := binary.LittleEndian
	const header, record, tail = 12, 64, 4
	if c.directoryFixed != nil || len(c.directory) != header+record+tail ||
		le.Uint32(c.directory) != 1 || le.Uint32(c.directory[4:]) != c.ServerID ||
		le.Uint32(c.directory[8:]) != 1 || le.Uint32(c.directory[header+record:]) != 0 {
		return c, fmt.Errorf("expected a single local directory record before port assignment")
	}
	first := c.directory[header : header+record]
	if string(bytes.TrimRight(first[:20], "\x00")) != fmt.Sprintf("#ch.%d", c.ChannelID) ||
		le.Uint32(first[20:24]) == 0 {
		return c, fmt.Errorf("directory does not match local channel %d/%d", c.ServerID, c.ChannelID)
	}
	rows := scriptChannelRowTypes(c.script)
	if c.Type == 0 || rows[[2]uint32{c.ServerID, c.ChannelID}] != c.Type {
		return c, fmt.Errorf("local channel %d/%d does not match the active script", c.ServerID, c.ChannelID)
	}
	firstRow := localRows(c.ServerID, rows)
	out := bytes.Clone(c.directory[:header+record])
	seen := map[uint32]bool{c.Type: true}
	for _, typ := range types {
		if seen[typ] {
			continue
		}
		number := firstRow[typ]
		if typ == 0 || number == 0 {
			return c, fmt.Errorf("no scripted room for channel type %d on server %d", typ, c.ServerID)
		}
		seen[typ] = true
		var row [record]byte
		copy(row[:20], fmt.Sprintf("#ch.%d", number))
		copy(row[20:24], first[20:24]) // same local capacity, zero active users
		out = append(out, row[:]...)
	}
	le.PutUint32(out[8:], uint32(len(seen)))
	c.directory = le.AppendUint32(out, 0)
	return c, nil
}

// LocalChannelRows lists the first available row of each channel type for
// the selected server group. It never imports a row from another group.
func (c Config) LocalChannelRows() map[uint32]uint32 {
	return localRows(c.ServerID, scriptChannelRowTypes(c.script))
}

func localRows(server uint32, rows map[[2]uint32]uint32) map[uint32]uint32 {
	first := make(map[uint32]uint32)
	for key, typ := range rows {
		gid, number := key[0], key[1]
		if gid == server && typ != 0 && number <= 65535 && (first[typ] == 0 || number < first[typ]) {
			first[typ] = number
		}
	}
	return first
}
