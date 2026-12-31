package main

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A stop closes the sockets first. Session defers (including activity saves)
// must finish before the SQLite store and the event log are closed.
type desktopConnections struct {
	mu       sync.Mutex
	clients  map[net.Conn]struct{}
	draining bool
	wg       sync.WaitGroup
}

func (d *desktopConnections) add(c net.Conn) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.draining {
		c.Close()
		return false
	}
	if d.clients == nil {
		d.clients = make(map[net.Conn]struct{})
	}
	d.clients[c] = struct{}{}
	d.wg.Add(1)
	return true
}

func (d *desktopConnections) done(c net.Conn) {
	d.mu.Lock()
	delete(d.clients, c)
	d.mu.Unlock()
	d.wg.Done()
}

func (d *desktopConnections) drain() {
	d.mu.Lock()
	d.draining = true
	active := make([]net.Conn, 0, len(d.clients))
	for c := range d.clients {
		active = append(active, c)
	}
	d.mu.Unlock()
	for _, c := range active {
		c.Close()
	}
	d.wg.Wait()
}

// Only the standard local 56.7 instance publishes a control file. The
// launcher requires both a matching process path and a per-run directory.
func waitDesktop567(out, db string, connections *desktopConnections) error {
	dir, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	save, err := filepath.Abs(db)
	if err != nil {
		return err
	}
	if err = os.MkdirAll("logs", 0700); err != nil {
		return err
	}
	state := filepath.Join("logs", "cn567-active.json")
	req := filepath.Join(dir, "stop.request")
	if err = os.Remove(req); err != nil && !os.IsNotExist(err) {
		return err
	}
	pid := os.Getpid()
	data, err := json.Marshal(map[string]any{"pid": pid, "database": save, "run": dir})
	if err != nil {
		return err
	}
	tmp := state + "." + strconv.Itoa(pid)
	if err = os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	defer os.Remove(tmp)
	if err = os.Rename(tmp, state); err != nil {
		return err
	}
	defer func() {
		if current, e := os.ReadFile(state); e == nil && string(current) == string(data) {
			os.Remove(state)
		}
	}()
	tick := time.NewTicker(350 * time.Millisecond)
	defer tick.Stop()
	for range tick.C {
		if b, e := os.ReadFile(req); e == nil && strings.TrimSpace(string(b)) == strconv.Itoa(pid) {
			os.Remove(req)
			connections.drain()
			return nil
		}
	}
	return nil
}
