package engine_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/waypointmu/gtfparser2/v2/engine"
	"github.com/waypointmu/gtfparser2/v2/engine/nullhost"
)

func TestMailSeam(t *testing.T) {
	h := nullhost.New()
	e, err := engine.Open(h.Seams())
	if err != nil {
		t.Fatal(err)
	}
	e.TypeIn(engine.System, "/set MAIL=/m")
	if !slices.Equal(h.Watched, []string{"/m"}) || h.Every != time.Minute {
		t.Errorf("watched %q every %v", h.Watched, h.Every)
	}
	h.Out = nil
	e.ReportMail([]string{"/m"})
	e.ReportMail([]string{"/m"})
	e.TypeIn(engine.System, "/test echo(strcat(nmail(), \" \", nmail))")
	var said []string
	for _, o := range h.Out {
		said = append(said, o.Text)
	}
	if got := strings.Join(said, "|"); got != "% You have new mail in /m|1 1" {
		t.Errorf("said %q", got)
	}
}

// Without the seam a script that asks is told once, and nothing else is said.
func TestMailUnsupported(t *testing.T) {
	h := &quietHost{}
	e := engine.New(h)
	e.ImportEnvironment([]string{"MAIL=/var/mail/x"})
	said := func() string { return strings.Join(h.said, "|") }
	run(t, e, "/test echo(1)")
	if said() != "1" {
		t.Fatalf("at start: %q", h.said)
	}
	h.said = nil
	run(t, e, "/set MAIL=/m")
	run(t, e, "/set maildelay=5")
	run(t, e, "/test echo(nmail())")
	if said() != "% Mail checking is not supported on this platform.|0" {
		t.Errorf("said %q", h.said)
	}
}
