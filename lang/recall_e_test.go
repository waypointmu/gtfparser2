package lang

import (
	"strings"
	"testing"
)

// HIST-05: /recall leaves error messages out unless -e is given.
func TestRecallErrors(t *testing.T) {
	in, h := newTest(nil)
	runLines(in, h, "/echo plain\n/nosuchcommand")
	if got := runLines(in, h, "/recall -g 10 *nosuchcommand*"); strings.Contains(got, "no such") {
		t.Errorf("without -e: %q", got)
	}
	if got := runLines(in, h, "/recall -g -e 10 *nosuchcommand*"); !strings.Contains(got, "no such") {
		t.Errorf("with -e: %q", got)
	}
	if help, usage, ok := in.Help("recall"); !ok || !strings.Contains(help, "-e") || usage == "" {
		t.Errorf("help %q %q %v", help, usage, ok)
	}
}
