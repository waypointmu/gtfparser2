package lang

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/bundle"
	"github.com/waypointmu/gtfparser2/v2/perm"
)

const compiledSample = `; a comment
/def greet = \
  /let n=0%; \
  /while (n < 3) /test ++n%; /echo pass %n%; /done%; \
  /if (n == 3 & {#}) /echo %{1-nobody} $(/echo %*) $[strlen("%*") + n]%; /endif
/def fail = /test nosuchfn()
/def -ag -t"hello *" trig = /echo -- heard %-1
/def piped = /echo a %| /echo b
/set x=1
/if (x) /def inblock = /echo in the block%; /endif
/def show = /list greet%; /echo ${greet}
`

type sampleHost struct {
	nullHost
	out []string
}

func (h *sampleHost) Echo(s string) { h.out = append(h.out, s) }
func (h *sampleHost) Warn(s string) { h.out = append(h.out, s) }

func compile(t testing.TB, strip bool, src string) (gtfx, syms []byte, stats CompileStats) {
	t.Helper()
	gtfx, syms, stats, err := Compile(bundle.Manifest{Name: "lib", Entry: "main.tf"},
		map[string][]byte{"main.tf": []byte(src)}, CompileOptions{Strip: strip})
	if err != nil {
		t.Fatal(err)
	}
	return gtfx, syms, stats
}

// mount loads a bundle's entry as a host would.
func mountAndLoad(t testing.TB, in *Interp, data, syms []byte) {
	t.Helper()
	mountAs(t, in, data, syms, (*Interp).MountBundle)
}

func mountAs(t testing.TB, in *Interp, data, syms []byte,
	mount func(*Interp, *bundle.Bundle, perm.Source, bool) (string, error)) {
	t.Helper()
	b, err := bundle.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if syms != nil {
		b.SetSymbols(func() ([]byte, error) { return syms, nil })
	}
	entry, err := mount(in, b, perm.Source{Channel: perm.SystemFile}, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := in.LoadFile(entry); err != nil {
		t.Fatal(err)
	}
}

func runSample(t *testing.T, data, syms []byte, cmds ...string) []string {
	t.Helper()
	h := &sampleHost{}
	in := New(h)
	mountAndLoad(t, in, data, syms)
	for _, c := range cmds {
		in.Exec(c)
	}
	return h.out
}

func runVouched(t *testing.T, data, syms []byte, cmds ...string) []string {
	t.Helper()
	h := &sampleHost{}
	in := New(h)
	mountAs(t, in, data, syms, (*Interp).MountVouchedBundle)
	for _, c := range cmds {
		in.Exec(c)
	}
	return h.out
}

var sampleRun = []string{"/greet a b", "/fail", "/piped", "/inblock", "/show", "/whence greet", "/whence inblock",
	"/set backslash=off", "/greet c", "/def greet = /echo new", "/greet", "/whence greet"}

// CB-08: the same from source, from code, and with the map.
func TestCompiledSameAsSource(t *testing.T) {
	src, err := bundle.Build(bundle.Manifest{Name: "lib", Entry: "main.tf"},
		map[string][]byte{"main.tf": []byte(compiledSample)})
	if err != nil {
		t.Fatal(err)
	}
	want := runSample(t, src, nil, sampleRun...)
	data, syms, stats := compile(t, false, compiledSample)
	if got := runSample(t, data, syms, sampleRun...); !slices.Equal(got, want) {
		t.Errorf("compiled:\n%q\nsource:\n%q", got, want)
	}
	if got := runVouched(t, data, syms, sampleRun...); !slices.Equal(got, want) {
		t.Errorf("vouched:\n%q\nsource:\n%q", got, want)
	}
	if stats.Bodies < 4 || stats.AsText < 1 {
		t.Errorf("stats %+v", stats)
	}
	// CB-05: without a map, places have no line.
	bare := runSample(t, data, nil, "/whence greet")
	if !slices.Contains(bare, "% macro greet: lib:main.tf") {
		t.Errorf("without a map: %q", bare)
	}
}

// Vouched, the stored code is what runs, and the stripped text is gone.
func TestCompiledStrip(t *testing.T) {
	data, syms, stats := compile(t, true, compiledSample)
	if stats.Stripped == 0 {
		t.Fatalf("stats %+v", stats)
	}
	out := runVouched(t, data, syms, "/greet a b", "/list greet", "/whence greet")
	all := strings.Join(out, "\n")
	if strings.Contains(all, "/while") || !strings.Contains(all, stripPrefix) || !strings.Contains(all, "pass 3") ||
		!strings.Contains(all, "lib:main.tf:2") {
		t.Errorf("stripped: %q", out)
	}
}

// CB-03: a map of another build is ignored, with one message.
func TestMapMismatch(t *testing.T) {
	data, _, _ := compile(t, false, compiledSample)
	_, other, _ := compile(t, false, compiledSample+"/set y=2\n")
	out := runSample(t, data, other, "/whence greet", "/whence trig")
	n := 0
	for _, s := range out {
		if strings.Contains(s, "symbol file ignored") {
			n++
		}
	}
	if n != 1 || !slices.Contains(out, "% macro greet: lib:main.tf") {
		t.Errorf("%q", out)
	}
}

// CB-06.
func TestInstructionSetRefused(t *testing.T) {
	data, err := bundle.BuildCompiled(bundle.Manifest{Name: "lib", Entry: "main.tf"}, InstructionSet+1,
		map[string][]byte{"main.tf": nil}, map[string][]byte{"main.tf": {compiledVersion}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := bundle.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	_, err = New(nullHost{}).MountBundle(b, perm.Source{Channel: perm.SystemFile}, false)
	if err == nil || !strings.Contains(err.Error(), "instruction set") {
		t.Errorf("got %v", err)
	}
}

// CB-10: sources are used only if they are the ones compiled.
func TestSourceDirs(t *testing.T) {
	data, syms, _ := compile(t, false, compiledSample)
	dir := t.TempDir()
	file := filepath.Join(dir, "main.tf")
	for _, c := range []struct {
		text string
		ok   bool
	}{{compiledSample + " ", false}, {compiledSample, true}} {
		os.WriteFile(file, []byte(c.text), 0o644)
		in := New(&sampleHost{})
		mountAndLoad(t, in, data, syms)
		if _, err := in.BundleSource("lib:main.tf"); err == nil {
			t.Error("a source with no folder")
		}
		in.AddSourceDir(dir)
		text, err := in.BundleSource("lib:main.tf")
		if (err == nil && string(text) == compiledSample) != c.ok {
			t.Errorf("ok %v: %q %v", c.ok, text, err)
		}
	}
}

// The stored form of code follows InstructionSet: change both together.
func TestInstructionSetFingerprint(t *testing.T) {
	const want = "set 2: e0b28fc0186286ae"
	data, _, _ := compile(t, false, compiledSample)
	b, _ := bundle.Parse(data)
	code, err := b.Section("main.tf")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(code)
	if got := fmt.Sprintf("set %d: %x", InstructionSet, sum[:8]); got != want {
		t.Errorf("%q, want %q: if code built before would now run differently, raise InstructionSet", got, want)
	}
}

// Every body of the libraries and cases at hand either passes the check of
// stored code or is one it does not take.
func TestStrictVerifyTakesCompilerOutput(t *testing.T) {
	var files []string
	for _, pattern := range []string{"../gtflib/*.tf", "../gtflib/tests/cases/*/*.case", "../gtflib/tests/cases/*/*/*.case",
		"../conformance/cases/*/*.case", "../conformance/cases/*/*/*.case"} {
		m, _ := filepath.Glob(pattern)
		files = append(files, m...)
	}
	in := New(nullHost{})
	bodies, refused := 0, 0
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		r := newLineReader(&Source{}, string(data), func(int, string) {})
		for {
			l, _, ok := r.read()
			if !ok {
				break
			}
			m, _ := parseDef(strings.TrimPrefix(l.text, "/def "))
			if !strings.HasPrefix(l.text, "/def ") || m == nil || m.Body == "" {
				continue
			}
			p, err := in.compileBody(m.Body, SourceMap{}, mode{backslash: true})
			if err != nil || !p.storable() {
				continue
			}
			bodies++
			if _, err := decodeCode(encodeCode(p.Code)); err != nil {
				refused++
				t.Errorf("%s: refused: %s", name, m.Body)
				if refused > 10 {
					t.FailNow()
				}
			}
		}
	}
	t.Logf("%d files, %d bodies", len(files), bodies)
}

// fuzzRun runs code that passed the check, to see that it cannot crash.
func fuzzRun(t *testing.T, c *Code) {
	in := New(nullHost{})
	in.Exec("/set max_instr=2000")
	in.Exec("/def other = /echo %*")
	// A name of the code may be a built-in that waits or leaves the machine.
	for _, list := range [][]uint32{c.cmds, c.calls} {
		for i := range list {
			list[i] = 0
			if len(c.strs) == 0 {
				c.strs = []string{"other"}
			}
		}
	}
	if c.strictVerify() != nil {
		return
	}
	c.text = "x"
	m := &Macro{Name: "fz", Body: "x", smap: SourceMap{}}
	m.pre = &precode{body: "x", code: c, stripped: true}
	if !in.define(m, in.Policy.Enter(perm.Source{Channel: perm.Console})) {
		return
	}
	in.Exec("/set mecho=on")
	in.Exec("/fz a b c")
}

// FuzzCode: no stored code may crash the engine (CB-09).
func FuzzCode(f *testing.F) {
	in := New(nullHost{})
	for _, body := range []string{
		"/let n=0%; /while (n < 3) /test ++n%; /if (n == 2) /break%; /endif%; /done",
		`/echo %1 %{2-x} %L %-L %R %P0 $(/other $[1.5 + {#} * x]) ${other} %?`,
		`/test (x =~ "a") ? other(x, y := 2) : (x | y & !z)%; /result x`,
		`/if /test 1%; /then /set y=$(/echo z)%; /elseif (x) /shift%; /else hi %; /endif`,
		`/return strcat("a", x += 1, ++x, -x, y ?: 3)`,
	} {
		p, err := in.compileBody(body, SourceMap{}, mode{backslash: true})
		if err != nil {
			f.Fatal(body, err)
		}
		data := encodeCode(p.Code)
		if _, err := decodeCode(data); err != nil {
			f.Fatal(body, err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := decodeCode(data)
		if err != nil {
			return
		}
		fuzzRun(t, c)
	})
}

// FuzzCompiledFile: the readers of a compiled file and a symbol file.
func FuzzCompiledFile(f *testing.F) {
	data, syms, _ := compile(f, false, compiledSample)
	b, _ := bundle.Parse(data)
	code, _ := b.Section("main.tf")
	f.Add(code, syms)
	f.Fuzz(func(t *testing.T, code, syms []byte) {
		if p, err := decodeFile(code); err == nil {
			p.decodeBodies()
		}
		parseSymbols(syms)
		data, err := bundle.BuildCompiled(bundle.Manifest{Name: "lib", Entry: "main.tf"}, InstructionSet,
			map[string][]byte{"main.tf": nil}, map[string][]byte{"main.tf": code})
		if err != nil {
			return
		}
		b, err := bundle.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		b.SetSymbols(func() ([]byte, error) { return syms, nil })
		in := New(nullHost{})
		in.Exec("/set max_instr=200")
		// Lines are as free as source: only those that stay put are run.
		p, err := decodeFile(code)
		if err != nil || slices.ContainsFunc(p.lines, func(l preLine) bool { return !strings.HasPrefix(l.text, "/def ") }) {
			return
		}
		if entry, err := in.MountVouchedBundle(b, perm.Source{Channel: perm.SystemFile}, false); err == nil {
			in.LoadFile(entry)
			in.Exec("/whence greet")
		}
	})
}

// Size and load time of the gtflib library, source bundle against compiled:
//
//	go test ./lang -run CompiledSizes -v -bench 'Bundle(Load|Bodies)' -benchmem
func TestCompiledSizes(t *testing.T) {
	_, files, src := gtflibFiles(t)
	m := bundle.Manifest{Name: "gtflib", Entry: "stdlib.tf"}
	for _, strip := range []bool{false, true} {
		gtfx, syms, stats, err := Compile(m, files, CompileOptions{Strip: strip})
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("strip %v: gtfx %d, map %d, source bundle %d; %+v", strip, len(gtfx), len(syms), len(src), stats)
	}
}

func gtflibFiles(t testing.TB) (string, map[string][]byte, []byte) {
	t.Helper()
	dir, err := filepath.Abs("../gtflib")
	if err != nil {
		t.Fatal(err)
	}
	files, err := bundle.Collect(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	data, err := bundle.Build(bundle.Manifest{Name: "gtflib", Entry: "stdlib.tf"}, files)
	if err != nil {
		t.Fatal(err)
	}
	return dir, files, data
}

func benchLoad(b *testing.B, compiled, strip bool) {
	_, files, data := gtflibFiles(b)
	if compiled {
		var err error
		data, _, _, err = Compile(bundle.Manifest{Name: "gtflib", Entry: "stdlib.tf"}, files, CompileOptions{Strip: strip})
		if err != nil {
			b.Fatal(err)
		}
	}
	path := filepath.Join(b.TempDir(), "gtflib.gtfx")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		in := New(nullHost{})
		if err := in.LoadFile(path); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBundleLoadSourceAgain(b *testing.B) { benchLoad(b, false, false) }
func BenchmarkBundleLoadCompiled(b *testing.B)    { benchLoad(b, true, false) }

// As an application loads what it ships and vouches for.
func BenchmarkBundleLoadVouched(b *testing.B)  { benchVouched(b, false) }
func BenchmarkBundleLoadStripped(b *testing.B) { benchVouched(b, true) }

func benchVouched(b *testing.B, strip bool) {
	_, files, _ := gtflibFiles(b)
	data, _, _, err := Compile(bundle.Manifest{Name: "gtflib", Entry: "stdlib.tf"}, files, CompileOptions{Strip: strip})
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		in := New(nullHost{})
		mountAs(b, in, data, nil, (*Interp).MountVouchedBundle)
	}
}

// Making every macro's code ready, as the first run of each does: from text,
// and from stored code (decoded and checked when its file loads).
func benchBodies(b *testing.B, compiled bool) {
	_, files, data := gtflibFiles(b)
	if compiled {
		data, _, _, _ = Compile(bundle.Manifest{Name: "gtflib", Entry: "stdlib.tf"}, files, CompileOptions{})
	}
	in := New(nullHost{})
	mountAs(b, in, data, nil, (*Interp).MountVouchedBundle)
	n := 0
	for b.Loop() {
		n = 0
		for _, m := range in.numbered {
			m.proto, m.err = nil, nil
			in.macroProto(m)
			n++
		}
	}
	b.ReportMetric(float64(n), "macros")
}

func BenchmarkBundleBodiesText(b *testing.B)   { benchBodies(b, false) }
func BenchmarkBundleBodiesStored(b *testing.B) { benchBodies(b, true) }

func BenchmarkBundleDecodeCheck(b *testing.B) {
	_, files, _ := gtflibFiles(b)
	in := New(nullHost{})
	var stats CompileStats
	var all []*preFile
	for name, text := range files {
		if strings.HasSuffix(name, ".tf") {
			f, _ := in.compileFile(string(text), CompileOptions{}, &stats)
			all = append(all, f)
		}
	}
	var stored [][]byte
	for _, f := range all {
		stored = append(stored, encodeFile(f))
	}
	for b.Loop() {
		for _, data := range stored {
			f, err := decodeFile(data)
			if err == nil {
				_, err = f.decodeBodies()
			}
			if err != nil {
				b.Fatal(err)
			}
		}
	}
}

// The value stack of stored code is bounded: a call with that many arguments
// is stored, and one more is left as text.
func TestStoredStackLimit(t *testing.T) {
	in := New(nullHost{})
	for _, args := range []int{65, maxBodyStack, maxBodyStack + 1} {
		// A variable first and last puts a reference low and high in the stack.
		body := "/test f(a," + strings.Repeat("1,", args-2) + "b)"
		p, err := in.compileBody(body, SourceMap{}, mode{backslash: true})
		if err != nil {
			t.Fatal(err)
		}
		_, err = decodeCode(encodeCode(p.Code))
		if (err == nil) != (args <= maxBodyStack) {
			t.Errorf("%d arguments: %v", args, err)
		}
		src := []byte("/def big = " + body + "\n")
		_, _, stats, err := Compile(bundle.Manifest{Name: "limit", Entry: "s.tf"}, map[string][]byte{"s.tf": src}, CompileOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if (stats.AsText == 0) != (args <= maxBodyStack) {
			t.Errorf("%d arguments: %+v", args, stats)
		}
	}
}
