package lang

import "testing"

func TestSpacedKey(t *testing.T) {
	names := []string{"Dragon_Realms", "Bob's Place", "a b", "A_B"}
	of := func(s string) string { return s }
	for name, want := range map[string]int{
		"dragon realms": 0, "Dragon_Realms": 0, "Bob's Place": 1, "bob_s_place": 1, "bob s place": 1,
		"A_B": 3, "a b": 2, "dragon": -1, "": -1,
	} {
		if got := findName(names, name, of); got != want {
			t.Errorf("%q: %d, want %d", name, got, want)
		}
	}
}
