package main

// Every tf run gets its own process group and a deadline. The deadline does not
// depend on what the harness is blocked on: killing the group breaks a stuck
// pipe or socket write as well as a stuck read.

import (
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

var (
	groupsMu sync.Mutex
	groups   = map[int]bool{} // process groups of the runs in progress
	onSignal sync.Once
)

type watchdog struct {
	pgid  int
	timer *time.Timer
	fired atomic.Bool
}

// startGroup starts cmd as the leader of a new process group that is killed
// after limit. The caller must call stop, before or after cmd.Wait.
func startGroup(cmd *exec.Cmd, limit time.Duration) (*watchdog, error) {
	// A group of its own no longer gets the terminal's signals: pass them on.
	onSignal.Do(func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		go func() {
			<-ch
			groupsMu.Lock() // held until exit, so no run starts meanwhile
			for g := range groups {
				syscall.Kill(-g, syscall.SIGKILL)
			}
			os.Exit(1)
		}()
	})
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = time.Second
	groupsMu.Lock()
	defer groupsMu.Unlock()
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	w := &watchdog{pgid: cmd.Process.Pid}
	groups[w.pgid] = true
	w.timer = time.AfterFunc(limit, func() {
		w.fired.Store(true)
		syscall.Kill(-w.pgid, syscall.SIGKILL)
	})
	return w, nil
}

// stop kills whatever is left of the group (only processes this run started).
func (w *watchdog) stop() {
	w.timer.Stop()
	syscall.Kill(-w.pgid, syscall.SIGKILL)
	groupsMu.Lock()
	delete(groups, w.pgid)
	groupsMu.Unlock()
}
