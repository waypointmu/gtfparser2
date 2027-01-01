package engine

import "github.com/waypointmu/gtfparser2/v2/lang"

// The history seam. The engine records the lines a world sends (ProcessLine),
// its own output, what is typed and /recordline. A client that keeps history
// of its own implements HistorySupplier for /recall to show it, and
// HistoryReceiver to be told of new lines.
type (
	HistoryID     = lang.HistoryID
	HistoryKind   = lang.HistoryKind
	HistoryLine   = lang.HistoryLine
	HistorySpan   = lang.HistorySpan
	HistoryRecord = lang.HistoryRecord
	HistoryOrigin = lang.HistoryOrigin
)

const (
	HistoryInput  = lang.HistoryInput
	HistoryLocal  = lang.HistoryLocal
	HistoryGlobal = lang.HistoryGlobal
	HistoryWorld  = lang.HistoryWorld

	FromOutput = lang.FromOutput
	FromWorld  = lang.FromWorld
	FromInput  = lang.FromInput
	FromScript = lang.FromScript
	FromHost   = lang.FromHost
)

// RecordHistory adds a line the client shows without the engine.
func (e *Engine) RecordHistory(id HistoryID, l HistoryLine) { e.in.RecordHistory(id, l) }

// History returns a history as /recall sees it.
func (e *Engine) History(id HistoryID) []HistoryLine { return e.in.History(id) }

// EditHistory is the lines submitted, for line editing.
func (e *Engine) EditHistory() []string { return e.in.EditHistory() }

// SetSecretInput keeps what is typed out of history, as while a server has
// echo off.
func (e *Engine) SetSecretInput(on bool) { e.in.SetSecretInput(on) }
