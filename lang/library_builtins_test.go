package lang

import (
	"io"
	"strings"
	"testing"
)

type writeFS struct{ memFS }

type memFile struct {
	strings.Builder
	fs   memFS
	path string
}

func (f *memFile) Close() error { f.fs[f.path] += f.String(); return nil }

func (w writeFS) OpenWrite(path string, appendTo bool) (io.WriteCloser, error) {
	if !appendTo {
		w.memFS[path] = ""
	}
	return &memFile{fs: w.memFS, path: path}, nil
}

func TestRulesLibraryBuiltins(t *testing.T) {
	runCases(t, []ruleCase{
		{"SYS-02", "/test echo(features('float'))\n/test echo(features('core'))\n/test echo(features('nope'))\n",
			"1\n0\n0"},
		{"FN-keycode", "/test echo(strcat('[', keycode('up'), ']'))\n/test echo(keycode('nope'))\n",
			"[]\n! keycode: unknown key name \"nope\"\n"},
		{"FN-tfopen", "/test h := tfopen('q')\n/test tfwrite(h, 'one')\n/test echo(tfreadable(h))\n" +
			"/test echo(tfread(h, x))\n/eval /echo %x\n/test echo(tfread(h, x))\n/test echo(tfclose(h))\n" +
			"/test echo(tfclose(h))\n/test echo(tfopen('n', 'z'))\n",
			"1\n3\none\n-1\n0\n! tfclose: 1: bad handle\n-1\n! tfopen: invalid mode 'z'\n-1"},
		{"MAC-33", "/def a1 = 1\n/def a2 = 2\n/def -t\"abc\" b = 3\n/test echo($(/purge a*))\n" +
			"/def p = /purge -t\"a*\"%; /echo %?\n/p\n", "\n1"},
		{"STAT-03", "/status_add -c a:1 b:1\n/status_add -Aa -s2 c:1\n/test echo(status_fields())\n" +
			"/status_rm c\n/test echo(status_fields())\n/status_add x y\n/status_edit nope\n" +
			"/status_add -r7 q\n/status_clear -r0\n/test echo(status_fields())\n",
			"a:1 :2 c:1 b:1\na:1 b:1\n! STATUS_ADD: Only one variable width status field is allowed.\n" +
				"! STATUS_EDIT: nope: no such field\n! STATUS_ADD: row 7 is out of range (0..5)\n"},
	})
}

func TestFN_fwrite(t *testing.T) {
	fs := memFS{}
	in, h := newTest(nil)
	in.FS = writeFS{fs}
	in.Run(`/test fwrite('/f', 'a')%;/test fwrite('/f', 'b')%;/test h := tfopen('/g', 'w')%;` +
		`/test tfwrite(h, 'c')%;/test tfclose(h)%;/test h := tfopen('/f', 'r')%;` +
		`/while (tfread(h, x) >= 0) /echo got %x%;/done`)
	if fs["/f"] != "a\nb\n" || fs["/g"] != "c\n" || strings.Join(h.out, "|") != "got a|got b" {
		t.Errorf("%q %q", fs, h.out)
	}
}
