package main

import (
	"slices"
	"strings"

	"github.com/waypointmu/gtfparser2/v2/attr"
	"github.com/waypointmu/gtfparser2/v2/lang"
)

// gameLine handles a line received from a connected world: triggers run, then
// the line is shown as rewritten unless gagged.
func gameLine(in *lang.Interp, h *host, world, text string) {
	show(h, world, in.ProcessLine(lang.Line{World: world, Text: text}))
}

// show puts a line on the screen; that of a world not in front stays in its
// history, as on the reference.
func show(h *host, world string, r lang.LineResult) {
	if !r.Gag && strings.EqualFold(world, h.world) {
		h.attributed(r.Text, r.Attrs, r.Spans)
	}
}

// attributed shows a line with its attributes, as escape sequences.
func (h *host) attributed(text, line string, spans []lang.HistorySpan) {
	h.log("-l", text)
	h.emit("show", attr.ToANSI(text, line, spans))
}

// EchoAttr is echo() with attributes.
func (h *host) EchoAttr(line, attrs string, spans []lang.HistorySpan, world string) {
	if world == "" || strings.EqualFold(world, h.world) {
		h.attributed(line, attrs, spans)
	}
}

// EchoRecalled shows a line of /recall as it was.
func (h *host) EchoRecalled(prefix string, l lang.HistoryLine) {
	spans := slices.Clone(l.Spans)
	for i := range spans {
		spans[i].Start, spans[i].End = spans[i].Start+len(prefix), spans[i].End+len(prefix)
	}
	h.attributed(prefix+l.Text, l.Attrs, spans)
}
