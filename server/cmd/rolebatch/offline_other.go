//go:build !windows

package main

import "os"

// Non-Windows build for offline tests. SQLite supplies the final write lock.
func checkOffline(path string) error   { return nil }
func publishNew(src, dst string) error { return os.Link(src, dst) }
