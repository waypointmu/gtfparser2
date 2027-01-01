package lang

import (
	"strings"
	"testing"

	"github.com/waypointmu/gtfparser2/v2/perm"
)

// eval gives the printed value of an expression, after running setup lines.
func eval(t *testing.T, expr string, setup ...string) string {
	t.Helper()
	in, h := newTest(nil)
	for _, s := range setup {
		in.Exec(s)
	}
	v, err := in.EvalExpr(expr)
	out := h.out
	if err != nil {
		out = append(out, err.Error())
	} else {
		out = append(out, v.String())
	}
	return strings.Join(out, "\n")
}

func TestExpressions(t *testing.T) {
	cases := []struct{ id, expr, want string }{
		{"EXP-01", `strcat(whatis(1)," ",whatis(1.5)," ",whatis(0:01)," ",whatis(time())," ",whatis(1e3)," ",whatis("s"))`,
			"int decimal decimal atime float string"},
		{"EXP-02a", `010+1`, "11"},
		{"EXP-02b", `"0x10"+0`, "0"},
		{"EXP-03a", `2000000000+2000000000`, "4000000000"},
		{"EXP-03b", `100000000000+1`, "100000000001"},
		{"EXP-03c", `9223372036854775807+0`, "9223372036854775807"},
		{"EXP-04", `strcat(1:30," ",0:10 - 0:00:30," ",0:01:01.5," ",-0:02)`, "5400.0 570.0 61.5 -120.0"},
		{"EXP-05a", `"a\nb \" q \\ z"`, `a\nb " q \ z`},
		{"EXP-05b", `'it\'s'`, "it's"},
		{"EXP-06a", `strcat("abc"+1," ","12abc"+0," ","1:30"+0," ",-"abc")`, "1 12 5400.0 0"},
		{"EXP-06b", `strcat("5"+"6"," ","1e3"+0," ",""+0," ",".5"+0)`, "11 1000. 0 0.5"},
		{"EXP-07", `" -1.5x"+0`, "-1.5"},
		{"EXP-08", `!"abc"`, "1"},
		{"EXP-09", `1 && 2`, "expression syntax error: expected operand, found '&'."},
		{"EXP-10", `strcat(1+2*3," ",10-3-2," ",3>2>1)`, "7 5 0"},
		{"EXP-11", `strcat("a"=="b"," ","10"<"9"," ",2=2," ",10=10==1)`, "1 0 1 1"},
		{"EXP-12", `strcat("a"=~"a"," ","a"=~"A"," ","a"!~"b")`, "1 0 1"},
		{"EXP-13a", `"Hello"=/"h*o"`, "1"},
		{"EXP-13b", `"x"=/"["`, "! glob error: unmatched '['\n0"},
		{"EXP-14", `strcat(3 & "y"," ","x" & 1," ",0 | "z"," ",5 | 9," ",1 & 2 | 3)`, "y x z 5 2"},
		{"EXP-15a", `strcat(7 ?: 3," ",0 ?: 3," ",2>1 ? "y" : "n")`, "7 3 y"},
		{"EXP-15b", `1 ? 2:3`, "expression syntax error: expected ':' after '?...', found end of body."},
		{"EXP-16", `strcat(7/2," ",-7/2," ",1.5+1.5," ",1.5*2," ",2.0*1," ",7/2.0," ",5/0.5)`, "3 -3 3.0 3. 2. 3.5 10."},
		{"EXP-18a", `strcat(x:=5,x+=2,x-=1,x*=3,x/=4,++x,--x)`, "57618454"},
		{"EXP-18b", `3 := 4`, "illegal object of assignment"},
		{"EXP-18c", `(1,2,3)`, "3"},
		{"EXP-19", `(y:=5, y - --y)`, "0"},
		{"EXP-20", `strcat("[",nothing,"]", pi > 3)`, "[]1"},
		{"EXP-26", `strcat(2/3.0," ",1e20," ",1e-7," ",1e3," ",1234567.0*1," ",-2.0*1," ",sqrt)`, "0.666666666666667 1e+20 1e-07 1000. 1234567. -2 "},
		{"EXP-26b", `strcat(1.50," ",100.000000," ",1.0/3*3," ",0.1+0.2," ",7.000001," ",1.123456789+1," ",0.000001*1)`,
			"1.5 100.0 1. 0.3 7.000001 2.123456789 1e-06"},
		{"ERR-5a", `1 +`, "expression syntax error: expected operand, found end of body."},
		{"ERR-5b", `(1`, "expression syntax error: expected ')' after '(...', found end of body."},
		{"ERR-5c", `1 ? 2`, "expression syntax error: expected ':' after '?...', found end of body."},
		{"ERR-5d", `1 2`, "expression syntax error: expected end of expression, found '2'."},
		{"ERR-5e", `2 ** 3`, "expression syntax error: expected operand, found '*'."},
		{"ERR-5f", `5 % 2`, "expression syntax error: expected end of expression, found '%'."},
		{"ERR-5g", `strlen(0x1)`, "expression syntax error: expected ',' or ')' after function argument, found 'x1'."},
		{"ERR-5h", `"abc`, `unmatched " in string literal`},
		{"ERR-5i", `strlen("a","b")`, "strlen: found 2 arguments, expected 1"},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			if got := eval(t, c.expr); got != c.want {
				t.Errorf("%s = %q, want %q", c.expr, got, c.want)
			}
		})
	}
}

func TestExpressionScripts(t *testing.T) {
	runCases(t, []ruleCase{
		{"EXP-17a", "/def t = /test 1/0%;/echo no\n/t\n/echo yes", "! t: division by zero\nyes"},
		{"EXP-17b", "/def t = /test 1.5e300*1e300\n/t", "! t: * operator: arithmetic overflow"},
		{"EXP-21", "/def t = /echo $[{1}] $[strcat({*},\"|\",{#},\"|\",{-1},\"|\",{9-dflt},\"|\",{L})]\n/t a b c",
			"a a b c|3|b c|dflt|c"},
		{"EXP-22", "/set v=1+2\n/def t = /echo $[%{v}]\n/t",
			"! t: Warning: \"%{v}\" substitution in expression is legal, but can be confusing.  Try using \"{v}\" instead.\n1+2"},
		{"EXP-23a", "/def strlen = /result 99\n/def t = /echo $[strlen(\"ab\")] $[strlen(\"ab\")]\n/t", "2 2"},
		{"EXP-23b", "/def mine = /result 5\n/def t = /echo $[MINE() + 1] $[echo(\"cmd\")]\n/t", "cmd\n6 1"},
		{"EXP-24", "/def p = /echo %# [%1] [%2] [%*] [%0]\n/test p(\"a b\",\"\",\"c\")", "3 [a b] [] [a b  c] [p]"},
		{"EXP-25a", "/def add = /result {1}+{2}\n/def t = /echo $[add(2,3)] $[whatis(add(2,3))]\n/t", "5 int"},
		{"EXP-25b", "/def stat = /test 1+1\n/def s = /set z=1\n/def t = /echo $[stat()] [$[s()]]\n/t", "2 []"},
		{"EXP-27", "/set sigfigs=3\n/def t = /echo $[1234567.0*1] $[1.0/3] $[1234567] $[1234567.123]\n/t",
			"1.23e+06 0.333 1234567 1234567.123"},
		{"EXP-28", "/def t = /set r=$[2.0*3]%;/set s=$[1.5+1.5]%;/set u=$[10/4]%;/set w=$[0.1+0.2]%;/echo %r %s %u %w $[r+1] $[s+1]\n/t",
			"6. 3.0 2 0.3 7.0 4.0"},
		{"EXP-text-kept", "/set v=007\n/def t = /echo %v $[v] $[v+0]\n/t", "007 007 7"},
	})
}

func TestVariables(t *testing.T) {
	runCases(t, []ruleCase{
		{"LVAR-01", "/set Ab=1\n/def t = /echo [%Ab] [%ab]\n/t\n/set 1bad=2", "[1] []\n! SET: illegal variable name: 1bad"},
		{"LVAR-02a", "/def t = /if (1) /let z=in%; /endif%; /echo z [%z]\n/t", "z [in]"},
		{"LVAR-02b", "/def t = /eval /let q=1%;/echo q [%q]\n/t", "q []"},
		{"LVAR-03", "/def outer = /let v=outerlocal%;/inner\n/def inner = /echo %v\n/outer", "outerlocal"},
		{"LVAR-04a", "/set b  hello  world  \n/def t = /echo [%b]\n/t", "[hello  world  ]"},
		{"LVAR-04b", "/set v=g\n/def o2 = /let v=loc%;/chg%;/echo %v\n/def chg = /set v=new%;/echo %v\n/o2\n/def t = /echo %v\n/t", "! o2: Warning:  Local variable \"v\" overshadows global variable of same name.\nloc\nloc\nnew"},
		{"LVAR-05", "/set name = v\n/def t = /echo [%name]\n/t", "! LOAD: Warning: '=' following space is part of value.\n[= v]"},
		{"LVAR-06", "/set q=1\n/set q\n/set nosuchvar", "% q=1\n% nosuchvar not set globally"},
		{"LVAR-07", "/set v=1\n/def t = /let v=2\n/t", "! t: Warning:  Local variable \"v\" overshadows global variable of same name."},
		{"LVAR-08", "/let tl=1\n/def t = /echo [%tl]\n/t", "[]"},
		{"LVAR-09", "/def t = /let c=5%;/unset c%;/echo [%c]\n/t", "[5]"},
		{"LVAR-10a", "/def o3 = /let v=loc3%;/as%;/echo %v\n/def as = /test v := \"assigned\"\n/o3", "assigned"},
		{"LVAR-10b", "/def a = /test nv := 4\n/a\n/def t = /echo %nv\n/t", "4"},
		{"LVAR-11", "/def t = /echo [$(/let q=1%;/echo %q)] [%q]\n/t", "[1] [1]"},
		{"LVAR-13", "/def t = /echo %#:%*%;/shift%;/echo %#:%*%;/shift 5%;/echo %#:[%*] [%?]\n/t a  b   c",
			"3:a  b   c\n2:b   c\n0:[] [0]"},
		{"LVAR-14", "/set borg=2\n/set borg=ON\n/set borg\n/set ptime=5\n/set ptime\n/set max_recur=-1",
			"! Invalid borg value \"2\".  Valid values are: off (0), on (1)\n% borg=on\n% ptime=5.0\n! max_recur must be an integer greater than or equal to 0"},
	})
}

func TestCoreRulings(t *testing.T) {
	runCases(t, []ruleCase{
		{"EXP-23c", "/def t = /echo $[@strlen(\"ab\")]\n/t", "! t: expression syntax error: expected operand, found '@'."},
		{"EXP-26c", "/def t = /echo $[123456789012345.123456+0] $[12345678901234567.0] $[99999999999999999999.0] $[0.1234567+0] $[whatis(0.123456)] $[whatis(0.1234567)]\n/t",
			"123456789012345.123456 12345678901234567.0 1e+20 0.1234567 decimal float"},
		{"EXP-26d", "/def t = /echo $[9000000000000000.5+0.6] $[-9000000000000000.5-0.6] $[1.5-2] $[-0.5+1] $[9000000000000000.5 > 9000000000000000.4]\n/t",
			"9000000000000001.1 -9000000000000001.1 -0.5 0.5 1"},
		{"LCTL-21a", "/def t = /test 7%;/if (0) a%;/elseif (0) b%;/endif%;/echo [%?]\n/t", "[7]"},
		{"LCTL-21b", "/def t = /test 3%;/while (0) /echo%;/done%;/echo [%?]\n/t", "[3]"},
		{"LCTL-22a", "/set max_instr", "% max_instr=1000000"},
		{"LCTL-22b", "/set x=/test eval({x})\n/def t = /test eval(x)\n/t", "! t: recursion count exceeded %max_recur (100)"},
		{"ERR-2a", "/load nope\n/load -q nope", "! LOAD: nope: file does not exist\n! LOAD: nope: file does not exist"},
		{"ERR-2b", "/test 1/0", "! division by zero"},
		{"LVAR-12a", "/set L=1\n/set P1=2\n/set R2=3",
			"! SET: Warning: \"L\" conflicts with the name of a special substitution, so it will not be accessible with a \"%L\" or \"{L}\" substitution.\n! SET: Warning: \"P1\" conflicts with the name of a special substitution, so it will not be accessible with a \"%P1\" or \"{P1}\" substitution."},
	})
}

func TestHostAuthority(t *testing.T) {
	in, _ := newTest(memFS{})
	if who := in.principal(); who.Rank() != perm.RankUser || who.IsTyped() {
		t.Errorf("LANE-03 no rules: rank %d typed %v", who.Rank(), who.IsTyped())
	}
	in.Do(perm.Source{}, func() {
		if in.principal().Rank() != perm.RankUntrusted {
			t.Error("LANE-03: an unknown source is untrusted")
		}
	})
	var typed, plain bool
	in.RegisterCommand("probe", func(in *Interp, _ string) Value {
		plain = in.who().IsTyped()
		return Int(1)
	})
	in.Exec("/probe")
	typed = plain
	in.Type("/probe")
	if typed || !plain {
		t.Errorf("LANE-12: Exec typed=%v, Type typed=%v", typed, plain)
	}
}
