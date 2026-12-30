package lang

import "testing"

func TestMacros(t *testing.T) {
	runCases(t, []ruleCase{
		{"LMAC-01", "/def a =    /echo [x]     \n/a", "[x]"},
		{"LMAC-02", "/def -- -dash = /echo dash\n/-dash", "dash"},
		{"LMAC-03", "/def -p\"1+2\" -F -mglob -t'a b' x = /echo x\n/x", "x"},
		{"LMAC-04a", "/def #x = y\n/def /y = z", "! DEF: illegal macro name \"#x\".\n! DEF: illegal macro name \"/y\"."},
		{"LMAC-04b", "/def if = y\n/def set = y", "! DEF: \"if\" is a reserved word.\n! DEF: \"set\" is a reserved word."},
		{"LMAC-05a", "/def a = /echo 1\n/def A = /echo 2\n/a", "! DEF: Redefined macro a\n2"},
		{"LMAC-05b", "/def a = /echo 1\n/set redef=off\n/def a = /echo 2\n/a", "! DEF: macro a already exists\n1"},
		{"LMAC-06", "/def a = /echo x\n/def a = /echo x\n/a", "x"},
		{"LMAC-07", "/def true = /echo mine\n/true", "mine"},
		{"LMAC-09", "/def -z a = 1\n/def -t\"unclosed a = 1\n/def -E\"1+\" a = 1\n/a",
			"! DEF -z: invalid option\n! DEF: options: -p<integer> -c<integer> -b<string> -B<string> -E<string> -t<string> -w<string> -h<string> -A<string> -a<string> -f<string> -P<string> -T<string> -FiI -n<integer> -1 -m<string> -q\n! DEF -t: unmatched \"\n! DEF -E: expression syntax error: expected operand, found end of body.\n! a: no such command or macro"},
		{"LMAC-10", "/def a = /echo %1 $[1]\n/def t = /echo ${a}\n/t", "/echo %1 $[1]"},
		{"LMAC-11", "/def m = /echo [%0] [%*]\n/M   hello   \n/zzz", "[m] [hello]\n! zzz: no such command or macro"},
		{"LMAC-12", "/def e = \n/def t = /e%;/echo [%?]\n/t", "> \n[1]"},
		{"LMAC-14a", "/def echo = /@echo wrapped %*\n/echo hi\n/@echo raw",
			"wrapped hi\nraw"},
		{"LMAC-14b", "/@test echo(\"at ok\")\n/def z = /echo z\n/@z", "at ok\n! z: not a builtin command"},
		{"LMAC-14c", "/def r = /return 5\n/def t = /!r%;/echo [%?]\n/t", "[0]"},
		{"LMAC-15", "/def t = //echo hi\n/t", "hi"},
		{"LMAC-18", "/set max_recur=3\n/def r = /echo %1%;/r $[%1+1]\n/r 1", "1\n! r: Warning: \"%1\" substitution in expression is legal, but can be confusing.  Try using \"{1}\" instead.\n2\n! r: recursion count exceeded %max_recur (3)"},
		{"undef", "/def a = x\n/undef a\n/a", "! a: no such command or macro"},
	})
}

func TestNotConnected(t *testing.T) {
	got := runFile(t, "/def t = hi%;/echo [%?]\n/t", false)
	if want := "! t: Not connected.\n[0]"; got != want { // LMAC-16
		t.Errorf("got %q want %q", got, want)
	}
}

func TestControl(t *testing.T) {
	runCases(t, []ruleCase{
		{"LCTL-01", "/IF (1) /echo upper%; /ENDIF", "upper"},
		{"LCTL-02a", "/if(1) /echo x%; /endif", "! if(1): no such command or macro"},
		{"LCTL-02b", "/def t = /if(1) /echo x%; /endif\n/t", "! t: unexpected /ENDIF in outer block"},
		{"LCTL-02c", "/def t = /while(0) /echo x%;/done\n/t", "! t: unexpected /DONE in outer block"},
		{"LCTL-03", "/def t = /echo a%;/if (1) /echo b\n/def u = /t%;/echo d\n/u",
			"! t: macro syntax error: expected /endif, found end of body.\nd"},
		{"LCTL-04", "/def t = /echo a%;/if (1 +) /echo b%; /endif\n/t", "! t: expression syntax error: expected operand, found ')'."},
		{"LCTL-05", "/set v=1) /echo INJECTED%%;/if (1\n/def t = /if (v =~ \"\") /echo no%; /else /echo yes%; /endif\n/t", "yes"},
		{"LCTL-06", "/def t = /if /test %1%; /then /echo yes%; /else /echo no%; /endif\n/t 1\n/t 0", "yes\nno"},
		{"LCTL-07", "/def t = /if (1) %; /echo a%; /endif\n/t",
			"! t: Warning: \"%;\" following \"/IF (...)\" sends blank line to server, which is probably not what was intended.\n> \na"},
		{"LCTL-08", "/def t = /if (nofunc()) /echo yes%; /else /echo no%; /endif%;/echo after\n/def u = /t%;/echo caller\n/u",
			"! t: nofunc: no such function\ncaller"},
		{"LCTL-09", "/def t = /if (%1 > 1) /echo big%; /elseif (%1 == 1) /echo one%; /else /echo small%; /endif\n/t 5\n/t 1\n/t 0",
			"! t: Warning: \"%1\" substitution in expression is legal, but can be confusing.  Try using \"{1}\" instead.\nbig\none\nsmall"},
		{"LCTL-10a", "/def t = /let i=0%;/while (i < 3) /echo i=%i%; /test ++i%; /done\n/t", "i=0\ni=1\ni=2"},
		{"LCTL-10b", "/def t = /set i=0%;/while /test i < 2%; /do /echo %i%; /test ++i%; /done\n/t", "0\n1"},
		{"LCTL-11", "/set n=0\n/while (n<2) /test ++n%; /echo n%n%; /done", "n%n\nn%n"},
		{"LCTL-12", "/def t = /while (1) /while (1) /break 2%; /done%; /echo no%; /done%; /echo out2\n/t", "out2"},
		{"LCTL-13a", "/def b3 = /echo a%; /break%; /echo b\n/def b4 = /b3%; /echo c\n/b4", "a\nc"},
		{"LCTL-13b", "/break\n/echo still", "still"},
		{"LCTL-14", "/def r = /return 5%;/echo no\n/def t = /r%;/echo [%?] $[r()]\n/t", "[5] 5"},
		{"LCTL-15", "/def q = /result 7\n/q\n/def t = /echo $[q()+1] / $(/q)\n/t", "7\n8 / 7"},
		{"LCTL-16", "/def t = /eval /return 3%;/echo after [%?]\n/t", "after [3]"},
		{"LCTL-17", "/def t = /echo [$(/return 1)]\n/t",
			"! t: /RETURN may be called only directly from a macro, not in $() command substitution.\n! t: unmatched ("},
		{"LCTL-18", "/def ex = /echo e1%;/exit%;/echo e2\n/def ex2 = /ex%;/echo e3\n/ex2\n/echo not read", "e1"},
		{"LCTL-20", "/def t = /test 0%;/echo [%?]%;/test \"s\"%;/echo [%?]%;/set a=1%;/echo [%?]%;/echo %?\n/t",
			"[0]\n[s]\n[1]\n1"},
		{"LCTL-21", "/def t = /test 5%;/if (0) /endif%;/echo [%?]\n/t", "[5]"},
		{"LCTL-22", "/set max_instr=20\n/while (1) /test 1%; /done\n/echo later",
			"! instruction count exceeded %max_instr (20).\nlater"},
	})
}

func TestErrors(t *testing.T) {
	runCases(t, []ruleCase{
		{"ERR-1", "/def t = /zzz%;/echo [%?]\n/t", "! t: zzz: no such command or macro\n[1]"},
		{"ERR-3a", "/def t = /echo a%;/echo $[nofunc()]%;/echo c\n/def u = /t%;/echo d\n/u", "a\n! t: nofunc: no such function\nd"},
		{"ERR-3b", "/def t = /test nofunc()%;/echo c\n/t", "! t: nofunc: no such function"},
		{"ERR-3c", "/def t = /echo e1%%;/test nofunc()%%;/echo e2\n/def u = /eval /echo e1%%;/test nofunc()%%;/echo e2%;/echo after [%?]\n/u",
			"e1\n! u: nofunc: no such function\nafter [0]"},
		{"ERR-3d", "/def t = /echo a $(/echo b%;/test nofunc(\\)%;/echo c) d%;/echo after\n/t",
			"! t: nofunc: no such function"},
		{"ERR-4", "/def t = /echo a%;/echo $[1+]\n/t", "! t: expression syntax error: expected operand, found ']'."},
		{"ERR-6a", "/def t = /endif\n/t", "! t: unexpected /ENDIF in outer block"},
		{"ERR-6b", "/def t = /while (1)\n/t", "! t: macro syntax error: expected /done, found end of body."},
		{"ERR-6c", "/def t = /if (1) /endif /echo x\n/t",
			"! t: macro syntax error: expected end of statement after /endif, found '/echo x'.  (Possibly missing '%;')"},
		{"ERR-6d", "/def t = /while (1) /break x%; /break%; /done\n/t",
			"! t: /BREAK syntax error: expected positive integer, found 'x'."},
		{"ERR-8", "/def t = /echo [$(/result 1)]\n/t",
			"! t: /RESULT may be called only directly from a macro, not in $() command substitution.\n! t: unmatched ("},
		{"ERR-10", "/def t = /echo first%;/zzz\n/t", "first\n! t: zzz: no such command or macro"},
	})
}
