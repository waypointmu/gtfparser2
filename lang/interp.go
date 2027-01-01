// Package lang is the language core: parsing, compiling and running scripts,
// values, variables, macros and control flow.
package lang

import (
	"errors"
	"fmt"
	"github.com/waypointmu/gtfparser2/v2/width"
	"hash/maphash"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/waypointmu/gtfparser2/v2/perm"
	"github.com/waypointmu/gtfparser2/v2/vfs"
)

// Interp is one script engine. One goroutine owns it; only Interrupt may be
// called from another.
type Interp struct {
	texts    textCache // textinfo.go
	Host     Host
	FS       FS
	Policy   *perm.Policy // never nil
	Patterns Patterns
	Tracer   Tracer
	// Debugger and profiler hooks (debug.go); dbg is nil when neither is on.
	dbg        *debugState
	loadedText map[FileID]string

	// Compiled bundles (compiled.go, symbols.go).
	codeUnits     []*codeUnit // by base
	positions     int         // position numbers given out
	compiledFiles map[FileID]*codeUnit
	sourceDirs    []string
	dirsGen       int
	LibDirs       []string
	// Home expands ~ when the variable HOME is unset, and WorkDir is where
	// relative names start ("": the file system's Getwd). See paths.go.
	Home, WorkDir string
	ownerOnly     bool // the start file being loaded is ./.tfrc (LANE-25)
	mail          mailState
	inStatus      bool     // a status field is being evaluated
	alerting      bool     // the diagnostic being printed is a safety notice
	testing       *testRun // set while a test feed runs
	scripts       scriptTable
	safeSkipped   []string  // user files a safe start left out
	profKept      *profiler // the figures of /profile off
	logs          []logFile
	tflib         string // what the engine last set %TFLIBDIR to
	Now           func() time.Time
	// WorldType gives a world's type for -T; nil means worlds have none.
	WorldType func(world string) string

	vars     map[string]*VarCell
	cmds     map[string]*CmdCell
	funcs    map[string]*Function
	numbered map[int]*Macro
	// bound indexes the numbered macros with a key binding.
	bound bindIndex
	// keyNames and keyNamesBound are set by bind_keynames().
	keyNames      int
	keyNamesBound map[string]bool
	lastNum       int
	caps          captures

	streams    map[int]*stream1 // opened by tfopen
	lastStream int
	status     [statusRows][]StatusField
	// diagnostics counts them; statusFailed is what stopped a status field.
	drawing      int  // status rows being drawn (debug_trace.go)
	restoring    bool // LoadState is putting definitions back
	diagnostics  int
	statusFailed map[string]string
	// watched is each world's latest lines, for /watchdog; watcher is who
	// turned /watchname on.
	watched map[string][]string
	watcher *perm.Principal
	// features is what the application switched with SetFeature.
	features map[string]bool
	lineSeq  uint64 // last line_ref() number
	// Width measures text for layout; nil is package width's own.
	Width  width.Measure
	ext    extState
	colors colors // the color variables (colors.go)

	ex     exec
	thrown *thrownError // an error on its way to a /catch
	// Asynchronous operations (async.go) and events (events.go).
	async     *asyncState
	current   *task // the task now running
	curProc   *Process
	waitNest  int // the nest at which /await may suspend; 0 none
	userHooks map[string][]*Macro
	// eventAliases are older names of hook events (hook_alias).
	eventAliases map[string]int
	listeners    []*listener
	event        *eventInfo // the event being handled
	emitting     int
	eventFn      func(*frame) bool
	floor        int // frame stack height of the running entry call
	outer        sink
	result       Value
	source       *perm.Source    // set by Do
	entryWho     *perm.Principal // authority of the current host call

	count, countBase, nextCheck uint64
	interrupted                 atomic.Bool

	// Suspension (suspend.go). slicing: the running run may yield.
	yield               func() bool
	slicing, suspending bool
	held, spare         *heldRun

	warned   uint8 // EXP-22 warnings already printed
	parseGen int
	cache    map[cacheKey]*cached
	// cacheEpoch counts the times a setting emptied it.
	cacheEpoch uint32
	sources    int

	vSigfigs, vMaxInstr, vMaxRecur, vBackslash, vRedef, vSub, vCurly *VarCell
	vBorg, vHook, vGag, vHilite, vMaxTrig, vMaxHook, vMatching       *VarCell
	vPtime, vLpquote                                                 *VarCell

	reg                registry
	trig               trigIndex
	hooks              [64][]*Macro
	nameWords          func(name string) string // SetWorldNameMessage
	optional           uint64                   // hook events the host enabled
	passes, passPool   []*pass
	fired              bool // a trigger has run: substitute() no longer warns
	trigRate, hookRate rate
	procs              []*Process
	lastPID            int
	last               Value // %? between runs
	ending             Ending
	nest               int // runs inside runs
	depth              int // macro and eval frames, for %max_recur
	argBufs            [][]Value
	cat                catBuffer
	numBuf             [2][24]byte
	seen               *[seenSlots]uint64 // hashes of text evaluated once
	seed               maphash.Seed
	verifyBuf          verifyBuf
	freeBufs           []*compileBuf // of text that has run
	lastGen            *generated
	// The slots the permanent numbers of built-ins index (numbers.go).
	cmdSlots               []*CmdCell
	fnSlots                []*Function
	freeCompiler           *compiler
	calls                  []*Call
	params                 []*argList
	vMecho                 *VarCell
	pending                []*pendingWrite
	compiling              []HistorySpan // attributes of the text being compiled
	varDepth               int
	passFn, hookFn, syncFn func(*frame) bool
	app                    appState // appapi.go
	// Random, if set, replaces the random source: a number in [0, n).
	Random func(n int64) int64
	// InstalledLibDir is what %TFLIBDIR names; "" is the first of LibDirs
	// (ENH-06).
	InstalledLibDir string
	// NameUnsent makes the not-connected warning name the world and the
	// line (ENH-14) instead of tf's words.
	NameUnsent bool
	// DataLimits lowers the limits on containers (DATA-82).
	DataLimits DataLimits
	dataFns    map[string]*Function // data_funcs.go
	spareTx    *changeTx            // data_value.go
	hist       history              // history.go
	vHistsize  *VarCell
	interop    interopState // interop.go
	bundles    bundleState  // bundle_load.go
	jails      []*perm.Jail // loaded and not unloaded
	jailUses   map[*perm.Jail]*jailUse
	jailLimits *JailLimits  // nil: DefaultJailLimits
	units      []*perm.Unit // script identities /grant may name
	ctx        *workspace   // of the code now running; context.go
	front      string
	worldIDs   bool // worlddb.go
	pinned     int  // calls under way that name their context
	spaces     map[string]*workspace
	lastSpace  *workspace
	spaceID    uint32
	// scopedCells are the variables with a binding for some world.
	scopedCells []*VarCell
	bindID      uint64      // the last binding a reference reached
	add         extrasState // extras.go

	// autoFiles are the files stand-ins name, by base name (autoload.go).
	autoFiles map[string][]autoRef

	wd string // the process's directory during a run (paths.go)
	// dirs are directories resolved during this run (realPath).
	dirs map[string]string
}

type cacheKey struct {
	text          string
	expr, literal bool
	at            SiteID
	column        int
}

type cached struct {
	p   *Proto
	err error
}

const (
	cacheLimit = 2048
	maxNest    = 100
	seenSlots  = 4096
)

// New returns an engine with the core commands and functions.
func New(h Host) *Interp {
	if h == nil {
		h = nullHost{}
	}
	in := &Interp{
		Host: h, FS: osFS{}, Now: time.Now, Policy: perm.New(), Patterns: newPatterns(),
		vars: map[string]*VarCell{}, cmds: map[string]*CmdCell{}, funcs: map[string]*Function{},
		numbered: map[int]*Macro{}, cache: map[cacheKey]*cached{},
		cmdSlots: make([]*CmdCell, len(commandNumbers)), fnSlots: make([]*Function, len(functionNumbers)),
	}
	for i, name := range commandNumbers {
		in.cmdSlots[i] = in.cmdCell(name)
	}
	in.reg.init()
	in.seed = maphash.MakeSeed()
	in.last = Int(1)
	for _, s := range coreSpecials {
		in.DefineSpecial(s)
	}
	in.vSigfigs, in.vMaxInstr, in.vMaxRecur = in.varCell("sigfigs"), in.varCell("max_instr"), in.varCell("max_recur")
	in.vCurly = in.varCell("warn_curly_re")
	in.vBackslash, in.vRedef, in.vSub = in.varCell("backslash"), in.varCell("redef"), in.varCell("sub")
	in.vBorg, in.vHook, in.vGag = in.varCell("borg"), in.varCell("hook"), in.varCell("gag")
	in.vHilite, in.vMaxTrig, in.vMaxHook = in.varCell("hilite"), in.varCell("max_trig"), in.varCell("max_hook")
	in.vMecho = in.varCell("mecho")
	in.vMatching, in.vPtime, in.vLpquote = in.varCell("matching"), in.varCell("ptime"), in.varCell("lpquote")
	for _, p := range []struct {
		name  string
		value float64
	}{{"pi", 3.14159265358979323846}, {"e", 2.71828182845904523536}} {
		c := in.varCell(p.name)
		c.global, c.isSet = floatValue(p.value, 15), true
		c.def, c.set = in.reg.builtin, in.reg.builtin
	}
	in.registerCommands()
	in.registerTriggers()
	in.registerProcesses()
	in.registerWorlds()
	in.registerFunctions()
	in.registerFiles()
	in.registerSystem()
	in.registerStatus()
	in.registerData()
	in.registerDevtools()
	in.registerHistory()
	in.registerInterop()
	in.command0("purge", in.purge)
	in.registerMore()
	in.registerAsync()
	in.registerEvents()
	in.registerSeams()
	in.registerExtras()
	in.SetIdentity(Identity{})
	return in
}

// Interrupt stops the running script at its next statement. It may be called
// from any goroutine; with nothing running it does nothing.
func (in *Interp) Interrupt() {
	in.interrupted.Store(true)
	in.interruptRuntime()
}

func (in *Interp) mode(literal bool) mode {
	return mode{literal: literal, backslash: in.enumOn(in.vBackslash)}
}

// body compiles text built at run time, through the cache.
func (in *Interp) body(text string, smap SourceMap, literal bool) (*Proto, error) {
	pos := smap.Position(0)
	k := cacheKey{text, false, literal, in.reg.siteAt(pos), pos.Column}
	return in.cachedProto(k, func() (*Proto, error) {
		p, err := in.compileBody(text, smap, in.mode(literal))
		if p != nil {
			for _, w := range p.warns {
				in.report("", "%s", w)
			}
		}
		return p, err
	})
}

func (in *Interp) expression(text string, smap SourceMap) (*Proto, error) {
	pos := smap.Position(0)
	k := cacheKey{text, true, false, in.reg.siteAt(pos), pos.Column}
	return in.cachedProto(k, func() (*Proto, error) { return in.compileExpr(text, smap) })
}

func (in *Interp) cachedProto(k cacheKey, build func() (*Proto, error)) (*Proto, error) {
	if c := in.cache[k]; c != nil {
		return c.p, c.err
	}
	p, err := build()
	if len(in.cache) >= cacheLimit {
		clear(in.cache)
	}
	in.cache[k] = &cached{p, err}
	return p, err
}

func (in *Interp) matcher(style MatchStyle, src string) (Matcher, error) {
	if in.Patterns == nil {
		return nil, errors.New("no pattern engine")
	}
	if i := int(style) - len(matchNames); i >= 0 && i < len(in.app.styles) {
		return in.app.styles[i].compile(src)
	}
	return in.Patterns.Compile(style, src)
}

// Do runs fn with host input coming from src (LANE-03).
func (in *Interp) Do(src perm.Source, fn func()) {
	old := in.source
	in.source = &src
	defer func() { in.source = old }()
	fn()
}

// ruled reports that system, admin or policy code has made a lane rule or
// protection. perm has no such method yet; it is picked up when it has one.
func (in *Interp) ruled() bool {
	r, ok := any(in.Policy).(interface{ HasRules() bool })
	return ok && r.HasRules()
}

// principal is the authority for a host call. A call that names no source is
// user while there are no lane rules and untrusted after, and is never typed
// (LANE-03, LANE-12). A call made while a script runs is combined with the
// running code's.
func (in *Interp) principal() *perm.Principal {
	in.hostContext()
	if p := in.interop.as; p != nil {
		if n := len(in.ex.frames); n > 0 {
			p = perm.Call(in.ex.frames[n-1].who, p)
		}
		return p
	}
	src := perm.Source{Channel: perm.Console}
	if in.source == nil && len(in.ex.frames) > 0 {
		// A host command called back while a script runs is that script.
		return in.ex.frames[len(in.ex.frames)-1].who.Stored()
	}
	if in.source != nil {
		src = *in.source
	} else if in.ruled() {
		src.Channel = perm.Unknown
	}
	p := in.Policy.Enter(src)
	if n := len(in.ex.frames); n > 0 {
		p = perm.Call(in.ex.frames[n-1].who, p)
	}
	return p
}

// Type runs a line the person entered at the keyboard. It is the only entry
// that gives the typed flag without Do.
func (in *Interp) Type(line string) (v Value) {
	in.Do(perm.Source{Channel: perm.Typed, Typed: true}, func() { v = in.Exec(line) })
	return v
}

// entry runs what push puts on the frame stack and returns its result. A call
// made while a script runs (from a host command) is nested in that run.
func (in *Interp) entry(who *perm.Principal, push func()) Value {
	if in.nest >= maxNest {
		in.report("", "too many nested calls")
		return Int(0)
	}
	if in.nest == 0 {
		in.wd, in.dirs = "", nil // the host may have changed directory or links
	}
	in.nest++
	defer func() { in.nest-- }()
	floor, result, outer, entryWho := in.floor, in.result, in.outer, in.entryWho
	slicing := in.slicing
	in.slicing = false // a Go caller is waiting: no suspension
	defer func() { in.slicing = slicing }()
	in.outer = screenSink{in}
	if n := len(in.ex.frames); n > 0 {
		in.outer = in.ex.top().out
		in.floor = n
	} else {
		in.floor = 0
		if in.held != nil && in.interrupted.Load() {
			in.held.stop = true // meant for the run that waits, too
		}
		in.interrupted.Store(false)
		in.ending = EndNormal
		in.app.shown = 0
		in.countBase, in.nextCheck = in.count, in.count
	}
	in.entryWho = who
	in.result = Int(1)
	push()
	in.run()
	if in.nest == 1 {
		in.flushWrites()
	}
	v := in.result
	in.floor, in.result, in.outer, in.entryWho = floor, result, outer, entryWho
	return v
}

// full guards memory against text that runs itself without a macro call.
func (in *Interp) full() bool {
	if len(in.ex.frames) < maxFrames {
		return false
	}
	in.report("", "too many nested calls")
	return true
}

// pushText compiles and pushes one piece of script text.
func (in *Interp) pushText(kind frameKind, text string, smap SourceMap, literal bool, ret retKind, ownScope bool) bool {
	if in.full() || kind == fEval && in.tooDeep() {
		return false
	}
	p, err := in.body(text, smap, literal)
	if err != nil {
		in.report("", "%s", err)
		return false
	}
	f := in.newFrame(kind, ret)
	f.p = p
	in.enter(f, ownScope)
	return true
}

// pushStyled is pushText for a value: substituted text that has attributes
// keeps them, and is then compiled each time.
func (in *Interp) pushStyled(kind frameKind, text Value, smap SourceMap, literal bool, ret retKind, ownScope bool) bool {
	spans := text.spans()
	if spans == nil {
		return in.pushText(kind, text.String(), smap, literal, ret, ownScope)
	}
	if in.full() || kind == fEval && in.tooDeep() {
		return false
	}
	in.compiling = spans
	p, err := in.compileBody(text.s, smap, in.mode(literal))
	in.compiling = nil
	if err != nil {
		in.report("", "%s", err)
		return false
	}
	f := in.newFrame(kind, ret)
	f.p = p
	in.enter(f, ownScope)
	return true
}

// typed is the map of a line or script the host gives.
func (in *Interp) typed() SourceMap {
	return SourceMap{Source: in.callSource(), Segs: []Segment{{0, 1, 1}}}
}

// evalSync evaluates a compiled expression, with no parameters, to the end
// before returning. It is used where selection needs an answer (-E).
func (in *Interp) evalSync(who *perm.Principal, p *Proto) Value {
	caller := in.who()
	return in.entry(who, func() {
		f := in.newFrame(fLine, rCmd)
		f.p, f.isFunc, f.args, f.who = in.empty(), true, &argList{}, who
		if caller != nil && caller != who {
			in.cross(f, caller, who)
		}
		in.enter(f, true)
		if len(p.code) > 0 {
			e := in.newFrame(fExpr, rReturn)
			e.p = p
			in.enter(e, false)
		}
	})
}

// empty is a frame with no code, to run a command from Go.
func (in *Interp) empty() *Proto { return &Proto{Code: &Code{}} }

// Exec runs one line like a typed one (but see Type): /cmd runs a command or macro, other text is
// sent to the current world (LEX-13, LEX-15).
func (in *Interp) Exec(line string) (v Value) {
	if in.feedsReader() {
		in.supply(line, false)
		return Int(1)
	}
	return in.RunLine(line)
}

// RunLine is Exec for a line that is not input: a script waiting for one does
// not get it.
func (in *Interp) RunLine(line string) (v Value) {
	outermost := len(in.ex.frames) == 0
	defer func() {
		if outermost {
			in.last = v
		}
	}()
	return in.entry(in.principal(), func() { in.execPush(line) })
}

func (in *Interp) execPush(line string) {
	if in.source != nil && in.source.Typed {
		in.recordTyped(line)
		in.echoIf(EchoTyped, line)
	}
	if !strings.HasPrefix(line, "/") {
		// A password goes to the server and nowhere else: not to SEND hooks.
		if in.source != nil && in.source.Typed && in.secretInput() {
			in.result = Bool(in.send(line))
			return
		}
		in.result = Bool(in.sendText(line))
		return
	}
	if !in.pushText(fLine, line, in.typed(), !in.enumOn(in.vSub), rCmd, true) {
		in.result = Int(0)
	}
}

// Run runs a macro-body script.
func (in *Interp) Run(script string) (v Value) {
	outermost := len(in.ex.frames) == 0
	defer func() {
		if outermost {
			in.last = v
		}
	}()
	return in.entry(in.principal(), func() {
		if !in.pushText(fLine, script, in.typed(), false, rCmd, true) {
			in.result = Int(0)
		}
	})
}

// Define adds a macro on behalf of the host.
func (in *Interp) Define(name, body string, options ...DefOption) bool {
	who := in.principal()
	m := &Macro{Name: name, Body: body, Options: options, smap: in.typed(), Site: in.hostSite()}
	var ok bool
	in.entry(who, func() { ok = in.define(m, who) })
	return ok
}

// EvalExpr evaluates an expression.
func (in *Interp) EvalExpr(src string) (Value, error) {
	p, err := in.expression(src, in.typed())
	if err != nil {
		return Value{}, err
	}
	return in.entry(in.principal(), in.evalPush(p)), nil
}

func (in *Interp) evalPush(p *Proto) func() {
	return func() {
		f := in.newFrame(fLine, rCmd)
		f.p, f.isFunc = in.empty(), true
		in.enter(f, true)
		if len(p.code) > 0 {
			e := in.newFrame(fExpr, rReturn)
			e.p = p
			in.enter(e, false)
		}
	}
}

// StartExpr is EvalExpr as a run that waits its turn and may be paused. world
// "" means the foreground. done gets the value, or the syntax error.
func (in *Interp) StartExpr(src, world string, done func(Value, error)) bool {
	old := in.ctx
	if world == "" {
		world = in.foreground()
	}
	var who *perm.Principal
	in.within(in.space(world), func() { who = in.principal() })
	in.ctx = in.space(world)
	p, err := in.expression(src, in.typed())
	if err != nil {
		in.ctx = old
		done(Value{}, err)
		return true
	}
	return in.begin(who, old, in.evalPush(p), func(v Value) {
		in.ctx = old
		done(v, nil)
	})
}

// loading is the state of a file being loaded.
type loading struct {
	src    *Source
	reader *lineReader
	line   fileLine
	quiet  bool
	// silent drops the notices of redefinition and conflict (/load -s);
	// inherited is what the loader asked, which ";;; /load -s end" restores.
	silent, inherited bool
	// keep: the file is loaded on demand (autoload.go).
	keep bool
}

// file is a checked script file ready to run.
type file struct {
	path string
	data []byte
	who  *perm.Principal
	unit *codeUnit // a compiled file: data is not its text
}

// candidates are the paths a name may mean (LOAD-01). A path the file system
// refuses to resolve is left out, and the first refusal returned.
func (in *Interp) candidates(name string) ([]string, error) {
	var paths []string
	if strings.HasPrefix(name, "~") {
		home, ok := in.Var("HOME")
		switch {
		case ok:
			paths = []string{home.String() + strings.TrimPrefix(name, "~")}
		case in.Home != "":
			paths = []string{in.Home + strings.TrimPrefix(name, "~")}
		}
	}
	if paths == nil {
		paths = []string{in.inDir(name)}
		if name != "" && name[0] != '/' && name[0] != '.' && name[0] != '~' {
			for _, d := range in.LibDirs {
				paths = append(paths, filepath.Join(in.ownPath(d), name))
			}
			// A library's own files come before one of the same name where
			// the person happens to be (LOAD-01).
			if len(paths) > 1 && in.fromLibrary() {
				paths = append(paths[1:], paths[0])
			}
		}
	}
	var first error
	out := paths[:0]
	for _, p := range paths {
		r, err := in.rewrite(p)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		out = append(out, r)
	}
	return out, first
}

// fromLibrary reports that the running statement is in a file of a library
// directory.
func (in *Interp) fromLibrary() bool {
	at := in.Location(in.site()).File
	return at != "" && in.inLibrary(in.fileKey(at))
}

// openFile finds a file, checks it and gives the authority to run it with. With a
// Policy.FS the permission layer reads the file and the returned bytes are
// run; without one the engine's FS reads it and it runs with the caller's
// authority. A nil caller is the host loading a user file.
func (in *Interp) openFile(name string, caller *perm.Principal) (file, error) {
	paths, err := in.candidates(name)
	if len(paths) == 0 {
		return file{}, err
	}
	// Before either reader below: appends may be waiting.
	in.flushWrites()
	if in.Policy.FS != nil {
		for i, p := range paths {
			paths[i] = in.abs(p)
		}
		if caller != nil {
			// /load needs fs:read whoever reads the file (LANE-26).
			var denied error
			readable := paths[:0]
			for _, p := range paths {
				if err := in.Policy.Check(caller, "fs:read:"+p); err != nil {
					denied = err
					continue
				}
				readable = append(readable, p)
			}
			if paths = readable; len(paths) == 0 {
				return file{}, denied
			}
		}
		req := perm.LoadRequest{Caller: caller, Channel: perm.UserFile, OwnerOnly: in.ownerOnly}
		l, err := in.Policy.LoadFirst(req, paths)
		if err != nil {
			return file{}, err
		}
		return file{path: l.Path, data: l.Data, who: l.Principal}, nil
	}
	// Without a seam that shows who owns a file, it runs no higher than user
	// (LANE-26).
	if caller != nil && caller.Rank() > perm.RankUser {
		caller = perm.Call(caller, in.Policy.Enter(perm.Source{Channel: perm.UserFile}))
	}
	var first error
	for _, p := range paths {
		var data []byte
		var err error
		if caller != nil {
			err = in.Policy.Check(caller, "fs:read:"+in.abs(p))
		}
		if err == nil {
			data, err = in.FS.ReadFile(p)
		}
		if err == nil {
			if caller == nil {
				caller = in.Policy.Enter(perm.Source{Channel: perm.UserFile, Path: p})
			}
			return file{path: p, data: data, who: caller}, nil
		}
		if first == nil {
			first = err
		}
	}
	return file{}, first
}

// loadError words a failure to open a file.
func loadError(name string, err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	// Worded like C's strerror, which capitalizes.
	msg := err.Error()
	var errno syscall.Errno
	if errors.As(err, &errno) && msg != "" && msg[0] >= 'a' && msg[0] <= 'z' {
		msg = string(msg[0]-'a'+'A') + msg[1:]
	}
	return name + ": " + msg
}

// FileLoaded reports whether the file at path has been loaded.
func (in *Interp) FileLoaded(path string) bool { return in.ext.files[in.fileKey(path)] > 0 }

// loadRank is what a mark in the load-once record is worth: a lower lane's mark
// does not stop a higher one from loading (LANE-20), and a jail's marks, kept
// under its own keys, stop nobody else.
func loadRank(who *perm.Principal, key string) (string, int) {
	if j := who.Jail(); j != nil {
		return fmt.Sprintf("%p\x00%s", j, key), 1
	}
	return key, who.Rank() + 1
}

// marked reports that record m has key from code of who's rank or higher.
func marked(m map[string]int, who *perm.Principal, key string) bool {
	k, rank := loadRank(who, key)
	return m[k] >= rank
}

// inLibrary reports whether path, resolved, is a file of a library directory.
func (in *Interp) inLibrary(path string) bool {
	for _, d := range in.LibDirs {
		if strings.HasPrefix(path, in.fileKey(in.ownPath(d))+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// recordLoaded puts key, a /loaded token or a resolved path, in the one record
// of what is loaded once, and in %_loaded_libs. It reports whether it was
// there already for who.
func (in *Interp) recordLoaded(key string, who *perm.Principal) bool {
	k, rank := loadRank(who, key)
	old := in.ext.loaded[k]
	if old >= rank {
		return true
	}
	if in.ext.loaded == nil {
		in.ext.loaded = map[string]int{}
	}
	in.ext.loaded[k] = rank
	// The variable only shows the record, and no jail's part of it.
	if old > 0 || who.Jail() != nil {
		return false
	}
	c := in.varCell("_loaded_libs")
	list := key
	if c.isSet && c.global.String() != "" {
		list = c.global.String() + " " + key
	}
	if err := in.setGlobal(nil, c, Str(list), in.site()); err != nil {
		in.report("", "%s", err)
	}
	return false
}

// skipsLoad reports a file that /load -o, or /require, does not run again:
// one that was loaded with at least the authority it would now run with.
// Without a /loaded line, /require skips library files and those recorded by
// -o (ENH-04).
func (in *Interp) skipsLoad(c *Call, path string, who *perm.Principal, once bool) bool {
	if !marked(in.ext.files, who, path) || !once &&
		!(strings.EqualFold(c.Name, "require") && (in.inLibrary(path) || marked(in.ext.loaded, who, path))) {
		return false
	}
	if once {
		in.recordLoaded(path, who)
	}
	return true
}

// skipsUnread is skipsLoad before the file is read, for the usual case of a
// file loaded already. The name is searched as openFile searches it, with the
// caller's permission to read asked of every candidate. The file the name now
// means must have run with at least the caller's authority, which is at least
// what it would run with now. In every other case, and when unsure, it says no
// and the file is opened and checked.
func (in *Interp) skipsUnread(c *Call, name string, once bool) bool {
	who := c.f.who
	if len(in.bundles.order) > 0 || strings.HasSuffix(strings.ToLower(name), ".gtfx") {
		return false
	}
	// A first load, the usual case otherwise, costs nothing more here.
	base := filepath.Base(name)
	if !slices.ContainsFunc(in.ext.fileOrder, func(p string) bool { return filepath.Base(p) == base }) {
		return false
	}
	paths, err := in.candidates(name)
	if err != nil {
		return false
	}
	// As openFile: without an owner to see, a file runs no higher than user.
	if in.Policy.FS == nil && who.Rank() > perm.RankUser {
		who = perm.Call(who, in.Policy.Enter(perm.Source{Channel: perm.UserFile}))
	}
	for _, p := range paths {
		if in.Policy.FS != nil {
			p = in.abs(p)
		}
		if in.Policy.Check(c.f.who, "fs:read:"+in.abs(p)) != nil {
			return false
		}
		switch there, known := in.fileThere(p); {
		case !known:
			return false
		case there:
			return in.skipsLoad(c, in.fileKey(p), who, once)
		}
	}
	return false
}

// fileThere reports whether there is a file at path, without reading it; known
// is false if that cannot be told.
func (in *Interp) fileThere(path string) (there, known bool) {
	var err error
	f, ok := in.FS.(vfs.FS)
	if !ok {
		return false, false
	}
	_, err = f.Stat(in.fileKey(path))
	return err == nil, err == nil || errors.Is(err, fs.ErrNotExist)
}

// noteFile remembers a file that is about to run. A library file is loaded
// once, however it was loaded first.
func (in *Interp) noteFile(path string, who *perm.Principal) {
	p := in.fileKey(path)
	if in.ext.files == nil {
		in.ext.files = map[string]int{}
	}
	if !slices.Contains(in.ext.fileOrder, p) {
		in.ext.fileOrder = append(in.ext.fileOrder, p)
	}
	k, rank := loadRank(who, p)
	in.ext.files[k] = max(in.ext.files[k], rank)
	if who.Jail() == nil {
		in.ext.files[p] = max(in.ext.files[p], 1) // FileLoaded
	}
	if in.inLibrary(p) {
		in.recordLoaded(p, who)
	}
}

// LoadedFiles lists the resolved paths of the files loaded, first load first.
func (in *Interp) LoadedFiles() []string { return slices.Clone(in.ext.fileOrder) }

// pushLoad pushes the frame that runs a file's lines one at a time.
// Without quiet, and unless a load around this one is quiet, it says which
// file it is loading.
func (in *Interp) pushLoad(fl file, ret retKind, quiet bool) *frame {
	for i := len(in.ex.frames) - 1; i >= in.floor && !quiet; i-- {
		if l := in.ex.frames[i].load; l != nil {
			quiet = l.quiet
		}
	}
	silent := in.silentLoad()
	// The library names its own files by TFLIBDIR.
	if c := in.varCell("TFLIBDIR"); !c.isSet {
		dir := in.InstalledLibDir
		if dir == "" && len(in.LibDirs) > 0 {
			dir = in.LibDirs[0]
		}
		if dir != "" {
			in.tflib = in.ownPath(dir)
			in.setGlobal(nil, c, Str(in.tflib), 0)
		}
	}
	in.sources++
	l := &loading{src: &Source{ID: in.sources, Name: fl.path, File: in.noteLoad(fl.path, fl.who)}, quiet: quiet, silent: silent, inherited: silent}
	autoLib, demanded := in.onDemand(fl.path)
	l.keep = demanded || in.keeping() != nil
	in.noteFile(fl.path, fl.who)
	in.noteSource(l.src.File, fl.who)
	var say func()
	if !quiet {
		say = func() { in.warn("% Loading commands from " + fl.path + ".") }
	}
	in.raise(evLOAD, fl.path, say)
	lib := in.loadingLib()
	if lib == "" {
		lib = autoLib // loaded on demand by name: still the library's
	}
	f := in.newFrame(fNative, ret)
	prev := f.who
	f.load, f.args, f.who, f.lib = l, &argList{}, fl.who, lib
	if prev != nil && prev != fl.who {
		in.cross(f, prev, fl.who)
	}
	text := string(fl.data)
	if fl.unit != nil {
		text = ""
		l.src.unit = fl.unit
		in.keepCompiled(l.src.File, fl.unit)
	} else {
		delete(in.compiledFiles, l.src.File)
		in.keepText(l.src.File, text)
	}
	l.reader = newLineReader(l.src, text, func(line int, msg string) {
		l.line.start, l.line.end = line, line
		if strings.Contains(msg, "possibly missing") {
			in.warnFile(l, line, msg)
		} else {
			in.reportIn("", "LOAD: %s", msg)
		}
	})
	l.reader.unit = fl.unit
	f.native = in.loadStep
	in.enter(f, true)
	return f
}

// silentLoad reports that the running code is in a file loading silently.
func (in *Interp) silentLoad() bool {
	for i := len(in.ex.frames) - 1; i >= in.floor; i-- {
		if l := in.ex.frames[i].load; l != nil {
			return l.silent
		}
	}
	return false
}

// silence makes the file just pushed, and what it loads, silent.
func (l *loading) silence() { l.silent, l.inherited = true, true }

// warnFile is the "name: line N:" form tf uses for a file's layout.
func (in *Interp) warnFile(l *loading, line int, msg string) {
	if line = in.line(line); line == 0 {
		in.warn(fmt.Sprintf("%% %s: %s", l.src.Name, msg))
		return
	}
	in.warn(fmt.Sprintf("%% %s: line %d: %s", l.src.Name, line, msg))
}

// loadStep runs the next line of a file (LEX-4, LEX-13).
func (in *Interp) loadStep(f *frame) bool {
	l := f.load
	if in.interrupted.Load() {
		return false
	}
	line, incomplete, ok := l.reader.read()
	if !ok {
		return false
	}
	l.line = line
	if d := l.reader.silent; d != 0 {
		l.silent, l.reader.silent = d > 0 || l.inherited, 0
	}
	in.app.notes, l.reader.notes = l.reader.notes, nil
	bad := line.text != "" && line.text[0] != '/'
	if bad {
		in.reportIn("", "LOAD: Invalid command. Aborting.")
	}
	if incomplete || bad {
		in.warnFile(l, line.start, "last command is incomplete because of trailing \\")
	}
	if bad {
		f.status = Int(0)
		return false
	}
	// A line of a file runs once, so its code uses buffers that are used
	// again when its frame ends.
	buf := in.compileBuf()
	p, err := in.compilerFor(buf, line.text, line.smap, in.mode(true)).body()
	if err != nil {
		in.reportIn("", "%s", err)
		return true
	}
	p.buf = buf
	for _, w := range p.warns {
		in.reportIn("", "%s", w)
	}
	in.countBase, in.nextCheck = in.count, in.count
	t := in.newFrame(fLine, rNone)
	t.p, t.args = p, &argList{}
	in.enter(t, true)
	return true
}

// LoadFile runs a script file for the host, as a user file unless Do says
// otherwise. It announces only the files the script loads.
func (in *Interp) LoadFile(path string) error { return in.loadFile(path, false) }

// LoadFileQuiet is LoadFile as /load -q: nothing is announced.
func (in *Interp) LoadFileQuiet(path string) error { return in.loadFile(path, true) }

func (in *Interp) loadFile(path string, quiet bool) error {
	in.hostContext()
	var caller *perm.Principal
	if in.source != nil || len(in.ex.frames) > 0 || in.interop.as != nil {
		caller = in.principal()
	}
	fl, err := in.open(path, caller)
	if err != nil {
		return errors.New(loadError(path, err))
	}
	in.entry(fl.who, func() {
		f := in.pushLoad(fl, rCmd, true)
		f.load.quiet = quiet
	})
	return nil
}
