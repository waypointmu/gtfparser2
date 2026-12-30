// Package match implements the four match styles of the script language
// (docs/specification/language/07-patterns.md): simple, glob, regexp and substr.
//
// A Pattern is compiled once, is immutable and is safe for concurrent use.
// Definitions (triggers, hooks) keep their *Pattern; patterns built from
// script strings at run time go through a Cache.
//
// Testing a glob, simple or substr pattern allocates nothing. So does a regexp
// whose required literal is absent from the text.
//
// # Filtering many patterns per line
//
// Each Pattern can report a literal that every matching text must contain
// (Required). A trigger index, built later, uses it like this:
//
//  1. Patterns with a literal go into one multi-string scanner over the ASCII
//     lower-cased line (the case folding belongs in the scanner's byte class
//     table, so that no lowered copy of the line is made). Folded and exact
//     literals share it; an exact literal then only gives a false candidate
//     now and then, which the full match rejects.
//  2. Patterns without one go on an "always try" list.
//  3. A line is scanned once. The candidates and the always list are walked in
//     trigger priority order and verified with Match or Find.
//
// The index holds only (literal, id) pairs, so adding and removing a
// definition never touches its Pattern. The contract it relies on is:
// if Match(text) is true and Required returns l, then l.In(text) is true.
// It is checked by the tests and fuzz targets of this package.
package match
