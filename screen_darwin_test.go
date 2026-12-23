package main

import "testing"

// A flag that is set in every normal login session shows that the answers from
// macOS are read correctly, without locking the screen for the test.
func TestSessionFlag(t *testing.T) {
	if err := loadSession(); err != nil {
		t.Fatal(err)
	}
	if sessionFlag("NoSuchFlag") {
		t.Error("a missing flag was set")
	}
	session := copySession()
	if session == 0 {
		t.Skip("no login session, for example over SSH")
	}
	release(session)
	if !sessionFlag("kCGSessionLoginDoneKey") {
		t.Error("could not read a flag that is set")
	}
}

func BenchmarkScreenLocked(b *testing.B) {
	for b.Loop() {
		screenLocked()
	}
}
