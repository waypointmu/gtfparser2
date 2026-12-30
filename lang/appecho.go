package lang

// AppEcho is a line the application puts out itself. It goes where echo()
// would: into the capture of the script that called the application, else to
// the screen, the histories and the logs. world "" is the current one.
func (in *Interp) AppEcho(world, text, attrs string, spans []HistorySpan) {
	if n := len(in.ex.frames); world == "" && n > 0 {
		if out := in.ex.top().out; out != nil {
			if _, screen := out.(screenSink); !screen {
				out.add(text)
				return
			}
		}
	}
	var a lineAttrs
	if attrs != "" {
		a, _ = parseAttrs(attrs, in.text("hiliteattr"))
	}
	spans = lineSpans(text, spans)
	at := world
	if at == "" {
		at = in.Here()
	}
	if !a.nohistory {
		in.record(&HistoryRecord{Line: HistoryLine{Text: text, Time: in.Now(), Attrs: a.String(), Spans: spans},
			Local: true, Global: true, World: at})
	}
	if h, ok := in.Host.(AttrEchoer); ok && (world != "" || attrs != "" || len(spans) > 0) {
		h.EchoAttr(text, attrs, spans, at)
	} else {
		in.Host.Echo(text)
	}
}

// AppWarn is a warning of the application's: shown as a diagnostic, and kept
// in the histories and logs as one. world "" is the current one.
func (in *Interp) AppWarn(world, text string) {
	if world == "" {
		in.warn(text)
		return
	}
	in.In(world, func() { in.warn(text) })
}
