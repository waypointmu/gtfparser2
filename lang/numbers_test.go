package lang

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// The permanent numbers may only be appended to. The file changes only by
// adding lines; this test fails when the table and the file differ.
func TestBuiltinNumbers(t *testing.T) {
	var b strings.Builder
	for i, n := range commandNumbers {
		fmt.Fprintf(&b, "command %d %s\n", i, n)
	}
	for i, n := range functionNumbers {
		fmt.Fprintf(&b, "function %d %s\n", i, n)
	}
	want, err := os.ReadFile("testdata/builtin_numbers.txt")
	if err != nil {
		t.Fatal(err)
	}
	if b.String() != string(want) {
		t.Errorf("numbers.go differs from testdata/builtin_numbers.txt; numbers are permanent, only append:\n%s", b.String())
	}
	if len(commandNumber) != len(commandNumbers) || len(functionNumber) != len(functionNumbers) {
		t.Error("a name has two numbers")
	}
	in := New(nil)
	for name, c := range in.cmds {
		if _, ok := commandNumber[name]; c.builtin != nil && !ok {
			t.Errorf("command %s has no number; append one", name)
		}
	}
	for name := range in.funcs {
		if _, ok := functionNumber[name]; !ok {
			t.Errorf("function %s has no number; append one", name)
		}
	}
}
