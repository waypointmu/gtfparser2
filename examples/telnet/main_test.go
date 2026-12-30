package main

import (
	"bufio"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestFilterAcrossReads(t *testing.T) {
	var f telnet
	var text, reply []byte
	in := []byte{'a', iac, do, 1, iac, sb, 24, 1, iac, se, 'b', iac, iac, iac, will, 3}
	for _, c := range in { // one byte at a time
		got, r := f.filter([]byte{c})
		text, reply = append(text, got...), append(reply, r...)
	}
	if string(text) != "ab\xff" || string(reply) != string([]byte{iac, wont, 1, iac, dont, 3}) {
		t.Fatalf("text %q reply %v", text, reply)
	}
}

func TestClient(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	server, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	server.SetDeadline(time.Now().Add(10 * time.Second))

	keys, keyboard := io.Pipe()
	screen, shown := io.Pipe()
	finished := make(chan error, 1)
	go func() { finished <- run(conn, keys, shown) }()

	output := make(chan string, 100)
	go func() {
		s := bufio.NewScanner(screen)
		for s.Scan() {
			output <- s.Text()
		}
	}()
	expect := func(want string) {
		t.Helper()
		for {
			select {
			case got := <-output:
				if strings.Contains(got, want) {
					return
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("never shown: %q", want)
			}
		}
	}
	from := bufio.NewReader(server)
	received := func(want string) {
		t.Helper()
		got, err := from.ReadString('\n')
		if err != nil || !strings.HasSuffix(got, want+"\r\n") {
			t.Fatalf("server got %q, %v; want %q", got, err, want)
		}
	}
	say := func(line string) { io.WriteString(keyboard, line+"\n") }

	say(`/def -t"* waves." back = wave %1`)
	say("look")
	received("look")
	server.Write([]byte{iac, do, 24})
	io.WriteString(server, "Ann waves.\r\n")
	expect("Ann waves.")
	received("wave Ann") // after the refusal of option 24
	say("/repeat -0.05 1 /send tick")
	received("tick")
	io.WriteString(server, "Name:")
	expect("Name:")

	keyboard.Close()
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
}
