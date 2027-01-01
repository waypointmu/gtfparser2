package engine_test

import (
	"testing"

	"github.com/waypointmu/gtfparser2/v2/engine"
)

// A file function that fails inside /try assigns nothing.
func TestFailedFileAssignsNothing(t *testing.T) {
	e, h, _ := scaled(t, "/def go = /let x=kept%; /try%; /(x := file_lines(\"missing\"))%; /echo -- not here%; "+
		"/catch %; /echo -- %x%; /endtry%; /try%; /(x := dir_list(\"nowhere\"))%; /catch %; /echo -- %x%; /endtry\n")
	e.Run("/load -q /a.tf", engine.Source{})
	h.said = nil
	e.Run("/go", engine.Source{})
	if len(h.said) != 2 || h.said[0] != "kept" || h.said[1] != "kept" {
		t.Errorf("said %q", h.said)
	}
}
