package main

import (
	"io"
	"testing"
	"time"
)

// .quit, .exit and a second Ctrl-C at the prompt leave; one Ctrl-C does not.
func TestLeaving(t *testing.T) {
	for _, way := range []string{".quit", ".exit", "ctrl-c"} {
		a, err := New(io.Discard, Options{Worlds: []string{"alpha"}, Fake: true})
		if err != nil {
			t.Fatal(err)
		}
		lines, idle, done := make(chan string), make(chan struct{}), make(chan struct{})
		go func() { a.loop(lines, idle); close(done) }()
		if way == "ctrl-c" {
			idle <- struct{}{}
			lines <- "/echo still here" // disarms
			idle <- struct{}{}
			lines <- "/echo here"
			idle <- struct{}{}
			idle <- struct{}{}
		} else {
			lines <- way
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal(way, "did not leave")
		}
	}
}
