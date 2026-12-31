package main

import (
	"net"
	"testing"
	"time"
)

func TestDesktopStopWaitsForSave(t *testing.T) {
	var d desktopConnections
	a, b := net.Pipe()
	defer b.Close()
	if !d.add(a) {
		t.Fatal("first connection")
	}
	saved := make(chan bool)
	go func() {
		defer d.done(a)
		a.Read(make([]byte, 1))
		close(saved)
	}()
	returned := make(chan bool)
	go func() { d.drain(); close(returned) }()
	select {
	case <-returned:
	case <-time.After(3 * time.Second):
		t.Fatal("connection not closed")
	}
	select {
	case <-saved:
	default:
		t.Fatal("returned before activity save")
	}
	c, other := net.Pipe()
	defer other.Close()
	if d.add(c) {
		t.Fatal("new connection during shutdown")
	}
}
