package main

// The reference: a real tf binary, run headless with pipes, with a fake game
// server on the loopback interface.

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// quiet is how long tf and the server must be silent before a step is done.
const quiet = 300 * time.Millisecond

type capture struct {
	mu   sync.Mutex
	out  []byte // tf's terminal output
	sent []byte // bytes the fake server received
	last time.Time
}

func (c *capture) pump(dst *[]byte, r io.Reader, done chan<- struct{}) {
	buf := make([]byte, 32<<10)
	for {
		n, err := r.Read(buf)
		c.mu.Lock()
		if len(*dst) < 4<<20 {
			*dst = append(*dst, buf[:n]...)
		}
		c.last = time.Now()
		c.mu.Unlock()
		if err != nil {
			if done != nil {
				close(done)
			}
			return
		}
	}
}

func (c *capture) size() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.out)
}

// wait blocks until cond holds (nil = no condition) and both ends are quiet.
func (c *capture) wait(from int, cond func(lines []string) bool, exited <-chan struct{}) error {
	start := time.Now()
	for {
		time.Sleep(10 * time.Millisecond)
		c.mu.Lock()
		idle := time.Since(c.last)
		ok := cond == nil || cond(screenLines(c.out[from:]))
		c.mu.Unlock()
		since := time.Since(start)
		if ok && idle >= quiet && since >= quiet {
			return nil
		}
		select {
		case <-exited:
			return errors.New("tf exited early")
		default:
		}
		if since > opTimeout {
			return errors.New("timeout waiting for tf")
		}
	}
}

// screenLines turns tf's terminal output into lines. N4: on a dumb terminal tf
// erases the input line with blanks and a carriage return before each line;
// what precedes the last carriage return of a line is that erasure.
func screenLines(b []byte) []string {
	parts := strings.Split(string(b), "\n")
	parts = parts[:len(parts)-1] // the last part is unterminated
	for i, p := range parts {
		p = strings.TrimRight(p, "\r")
		parts[i] = mark(p[strings.LastIndexByte(p, '\r')+1:])
	}
	return parts
}

func has(line string) func([]string) bool {
	return func(l []string) bool {
		for _, x := range l {
			if x == line {
				return true
			}
		}
		return false
	}
}

// stripTelnet removes telnet negotiation from what the server received.
func stripTelnet(b []byte) []byte {
	var out []byte
	for i := 0; i < len(b); i++ {
		if b[i] != 255 || i+1 >= len(b) {
			out = append(out, b[i])
			continue
		}
		switch cmd := b[i+1]; {
		case cmd == 255:
			out = append(out, 255)
			i++
		case cmd >= 251: // WILL WONT DO DONT
			i += 2
		case cmd == 250: // subnegotiation, to IAC SE
			j := bytes.Index(b[i:], []byte{255, 240})
			if j < 0 {
				return out
			}
			i += j + 1
		default:
			i++
		}
	}
	return out
}

// tfLimit bounds one whole case run; each step also has opTimeout.
const tfLimit = 2 * time.Minute

func runTF(c *Case, tf, lib string) (res *Result, err error) {
	dir, err := tempDir()
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	port := fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)

	var peerLn net.Listener
	peerPort := ""
	if c.Two {
		if peerLn, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return nil, err
		}
		defer peerLn.Close()
		peerPort = fmt.Sprint(peerLn.Addr().(*net.TCPAddr).Port)
	}

	script := filepath.Join(dir, "case.tf")
	prelude := filepath.Join(dir, "prelude.tf")
	pre := "/set wrap=off\n/set more=off\n/addworld w 127.0.0.1 " + port +
		"\n"
	if c.Two {
		pre += "/addworld v 127.0.0.1 " + peerPort + "\n"
	}
	pre += "/echo @@BEGIN\n/load -q " + script + "\n/echo @@LOADED\n"
	for p, s := range map[string]string{script: c.Script, prelude: pre} {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			return nil, err
		}
	}

	cmd := exec.Command(tf, "-L"+lib, "-n", "-f"+prelude)
	cmd.Dir = dir
	term := "dumb"
	if c.Attrs {
		term = "xterm-256color"
	}
	cmd.Env = []string{"TERM=" + term, "HOME=" + dir, "PATH=/usr/bin:/bin", "LANG=en_US.UTF-8", "LC_ALL=en_US.UTF-8", "COLUMNS=2000", "LINES=24"}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = pw, pw
	dog, err := startGroup(cmd, tfLimit)
	if err != nil {
		pw.Close()
		pr.Close()
		return nil, err
	}
	pw.Close()
	cp := &capture{last: time.Now()}
	eof := make(chan struct{})
	go cp.pump(&cp.out, pr, eof)
	exited := make(chan struct{})
	var waitErr error
	go func() { waitErr = cmd.Wait(); close(exited) }()
	defer func() {
		if dog.fired.Load() {
			res, err = nil, fmt.Errorf("tf killed after %v", tfLimit)
		}
		dog.stop()
		<-exited
		pr.Close()
	}()

	if err := cp.wait(0, has("@@LOADED"), exited); err != nil {
		return nil, fmt.Errorf("load: %w: %q", err, tail(screenLines(cp.out)))
	}
	r := &Result{}
	all := screenLines(cp.out)
	begin, loaded := -1, -1
	for i, l := range all {
		if l == "@@BEGIN" && begin < 0 {
			begin = i
		}
		if l == "@@LOADED" {
			loaded = i
		}
	}
	if begin < 0 {
		return nil, errors.New("no begin marker")
	}
	r.Shown = append(r.Shown, all[begin+1:loaded]...)

	typeLine := func(s string) error {
		_, err := io.WriteString(stdin, s+"\n")
		return err
	}
	// collect appends what appeared since from, without tf's echo of the typed line.
	collect := func(from int, echoed string, isType bool) {
		cp.mu.Lock()
		l := screenLines(cp.out[from:])
		cp.mu.Unlock()
		for _, x := range l {
			if isType && x == echoed {
				isType = false
				continue
			}
			r.Shown = append(r.Shown, x)
		}
	}

	var conn, peer net.Conn
	var peerSent []byte
	// connect makes tf connect to world, which is then in front.
	connect := func(world string, ln net.Listener, sent *[]byte) (net.Conn, error) {
		accepted := make(chan net.Conn, 1)
		go func() {
			if cn, err := ln.Accept(); err == nil {
				accepted <- cn
			}
		}()
		from := cp.size()
		if err := typeLine("/connect " + world); err != nil {
			return nil, err
		}
		var cn net.Conn
		select {
		case cn = <-accepted:
		case <-time.After(opTimeout):
			return nil, errors.New("tf did not connect")
		}
		go cp.pump(sent, cn, nil)
		if err := cp.wait(from, nil, exited); err != nil {
			return cn, err
		}
		from = cp.size()
		marker := "@@CONN" + world
		if err := typeLine("/echo " + marker); err != nil {
			return cn, err
		}
		return cn, cp.wait(from, has(marker), exited)
	}
	if c.Two {
		peer, err = connect("v", peerLn, &peerSent)
		if peer != nil {
			defer peer.Close()
		}
		if err != nil {
			return nil, err
		}
	}
	if c.NeedsGame() {
		conn, err = connect("w", ln, &cp.sent)
		if conn != nil {
			defer conn.Close()
		}
		if err != nil {
			return nil, err
		}
	}

	for _, s := range c.Steps {
		from := cp.size()
		if s.Wait > 0 {
			time.Sleep(s.Wait)
			err = cp.wait(from, nil, exited)
		} else if s.Game {
			to := conn
			if s.Peer {
				to = peer
			}
			if _, err := io.WriteString(to, s.Text+"\r\n"); err != nil {
				return nil, err
			}
			err = cp.wait(from, nil, exited)
		} else {
			if err := typeLine(s.Text); err != nil {
				return nil, err
			}
			err = cp.wait(from, has(s.Text), exited)
		}
		if err != nil {
			return nil, fmt.Errorf("step %q: %w: %q", s.Text, err, tail(screenLines(cp.out[from:])))
		}
		collect(from, s.Text, !s.Game && s.Wait == 0)
	}

	from := cp.size()
	if err := typeLine(statusProbe); err != nil {
		return nil, err
	}
	gotStatus := func(l []string) bool { return takeStatus(l) != "<no status>" }
	if err := cp.wait(from, gotStatus, exited); err != nil {
		return nil, fmt.Errorf("status: %w", err)
	}
	cp.mu.Lock()
	r.Status = takeStatus(screenLines(cp.out[from:]))
	if conn != nil {
		sc := bufio.NewScanner(bytes.NewReader(stripTelnet(cp.sent)))
		for sc.Scan() {
			r.Sent = append(r.Sent, strings.TrimRight(sc.Text(), "\r"))
		}
	}
	if peer != nil {
		sc := bufio.NewScanner(bytes.NewReader(stripTelnet(peerSent)))
		for sc.Scan() {
			r.Sent = append(r.Sent, "v> "+strings.TrimRight(sc.Text(), "\r"))
		}
	}
	cp.mu.Unlock()

	typeLine("/quit")
	stdin.Close()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		return nil, errors.New("tf did not quit")
	}
	if waitErr != nil {
		return nil, fmt.Errorf("tf ended badly: %w", waitErr)
	}
	<-eof
	for _, l := range screenLines(cp.out) {
		if why := forbidden(&Result{Shown: []string{l}}); why != "" {
			return nil, errors.New(why)
		}
	}
	if c.Two {
		dropScreen(r)
	}
	normalize(r, Places{Dir: dir, Lib: lib, Port: port, Peer: peerPort})
	return r, nil
}

func tail(l []string) []string {
	if len(l) > 6 {
		l = l[len(l)-6:]
	}
	return l
}
