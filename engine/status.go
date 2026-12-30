package engine

// StatusRow is a status row drawn width columns wide: the text, and the
// attributes of its parts. value supplies internal fields (@more, @read,
// @log...) the application knows; it may be nil. Call it again when the
// application's StatusChanged says so, or when what it shows changes.
func (e *Engine) StatusRow(row, width int, value func(name string) (string, bool)) (text string, spans []HistorySpan) {
	defer e.direct("status row")()
	e.system(func() { text, spans = e.in.RenderStatus(row, width, value) })
	return text, spans
}
