package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

type attrHost struct {
	*host
	warned []string
}

func (h *attrHost) WarnAttr(line, attrs string) { h.warned = append(h.warned, attrs+"|"+line) }

func TestMessageStyles(t *testing.T) {
	h := &attrHost{host: &host{}}
	e := engine.New(h)
	run(t, e, "/set error_attr=Cred")
	run(t, e, "/test nosuch()")
	if len(h.warned) == 0 || !strings.HasPrefix(h.warned[0], "Cred|") {
		t.Errorf("error style: %q %q", h.warned, h.host.out)
	}
}

func TestPrivateFiles(t *testing.T) {
	box := filepath.Join(t.TempDir(), "mbox")
	if err := os.WriteFile(box, []byte("From a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := &host{}
	e := engine.New(h)
	run(t, e, "/test echo(file_private(\""+box+"\"))")
	if said := strings.Join(h.out, "|"); said != "1" {
		t.Errorf("said %q", said)
	}
	if i, _ := os.Stat(box); i.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", i.Mode())
	}
}
