package channel

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func localContentSeed(t *testing.T) Config {
	t.Helper()
	c, err := Load("../../configs/channel.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err = c.WithScriptFixture("../../../launcher/fixtures/script-v5-17gid-cn.bin")
	if err != nil {
		t.Fatal(err)
	}
	dir := "../../fixtures/local-2-33"
	if _, err := os.Stat(filepath.Join(dir, "directory.bin")); os.IsNotExist(err) {
		// Local endpoint fixtures need not be checked into the repository.
		dir = t.TempDir()
		raw := make([]byte, 80)
		for _, i := range []int{0, 8} {
			binary.LittleEndian.PutUint32(raw[i:], 1)
		}
		binary.LittleEndian.PutUint32(raw[4:], 2)
		copy(raw[12:], "#ch.33")
		binary.LittleEndian.PutUint32(raw[32:], 10)
		if err := os.WriteFile(filepath.Join(dir, "directory.bin"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err = c.WithDirectoryFixtures(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLocalBakalChannelDirectory(t *testing.T) {
	base := localContentSeed(t)
	original := bytes.Clone(base.directory)
	c, err := base.WithLocalChannelTypes(82, 22, 82)
	if err != nil {
		t.Fatal(err)
	}
	c, ids, err := c.WithDirectoryPortBase(40629)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0].ChannelNo != 33 || ids[0].Type != 22 || ids[0].Port != 40629 ||
		ids[1].GID != 2 || ids[1].ChannelNo != 20 || ids[1].Type != 82 || ids[1].Port != 40630 {
		t.Fatalf("unexpected channel identities: %+v", ids)
	}
	if active := base.WithRecordIdentity(ids[1]); active.ServerID != 2 || active.ChannelID != 20 || active.Type != 82 {
		t.Fatalf("incorrect target identity: %d/%d type %d", active.ServerID, active.ChannelID, active.Type)
	}
	out, err := c.Directory("127.0.0.1:39401")
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if len(out) != 144 || le.Uint32(out[8:]) != 2 || le.Uint32(out[140:]) != 0 ||
		string(bytes.TrimRight(out[76:96], "\x00")) != "#ch.20" || le.Uint32(out[96:]) != 10 ||
		le.Uint32(out[100:]) != 0 || string(bytes.TrimRight(out[104:136], "\x00")) != "127.0.0.1" ||
		le.Uint32(out[136:]) != 40630 {
		t.Fatalf("bad local directory: %x", out)
	}
	if _, err := selectDirectory(out, 2); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(base.directory, original) || !bytes.Equal(base.Script(), c.Script()) {
		t.Fatal("sender mutated original fixtures")
	}
}

func TestLocalChannelTypesRejectUnsourcedAndWrongGroup(t *testing.T) {
	c := localContentSeed(t)
	for _, typ := range []uint32{0, 256, 65536} {
		if _, err := c.WithLocalChannelTypes(82, typ); err == nil {
			t.Fatalf("unexpected channel type %d accepted", typ)
		}
	}
	fixed, _, err := c.WithDirectoryPortBase(40629)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixed.WithLocalChannelTypes(82); err == nil {
		t.Fatal("expanded after assigning ports")
	}
	c.script = []byte("[server] 2\n33 `sky` 22 `[sky]`\n[/server]\n" +
		"[server] 6\n20 `other` 82 `[bakal_raid]`\n[/server]\n")
	if _, err := c.WithLocalChannelTypes(82); err == nil {
		t.Fatal("borrowed another server group's room")
	}
}
