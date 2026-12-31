package lang

// Containers in saved state (35-saved-state.md). A variable's value is saved as
// its JSON text, which does not tell a set, queue, table or pattern set from a
// list, nor hold their settings. A shape says that beside the text.

import (
	"errors"
	"strconv"
)

// savedShape is what the JSON text of a container leaves out.
type savedShape struct {
	Kind    string   `json:"kind"`
	Limit   int      `json:"limit,omitempty"` // of a ring
	Style   string   `json:"style,omitempty"` // a pattern set's default
	Key     string   `json:"key,omitempty"`   // a table's
	Indexes []string `json:"indexes,omitempty"`
	// Items are the shapes of the elements that need one, by position, or in
	// a map by key.
	Items map[string]*savedShape `json:"items,omitempty"`
}

// shapeOf is nil where the JSON text says it all: scalars, and lists and maps
// of such.
func shapeOf(v Value) *savedShape {
	if !v.isData() {
		return nil
	}
	s := v.obj().Read()
	sh := &savedShape{Kind: v.kind.String()}
	switch v.kind {
	case KSet:
		return sh
	case KPatset:
		sh.Style = styleName(s.Meta.(*patMeta).style)
		return sh
	case KQueue:
		if m, ok := s.Meta.(*ringMeta); ok {
			sh.Limit = m.cap
		}
	case KTable:
		m := s.Meta.(*tableMeta)
		sh.Key, sh.Indexes = m.key, m.indexed
	}
	i := 0
	s.All(func(_ int, e *entry) bool {
		if item := shapeOf(e.Val); item != nil {
			at := e.Key
			if v.kind != KMap {
				at = strconv.Itoa(i)
			}
			if sh.Items == nil {
				sh.Items = map[string]*savedShape{}
			}
			sh.Items[at] = item
		}
		i++
		return true
	})
	if sh.Items == nil && (v.kind == KList || v.kind == KMap) {
		return nil
	}
	return sh
}

var errShape = errors.New("saved value does not fit its kind")

// restoreContainer rebuilds a saved container. State written without shapes
// names the kind of the outermost one only, which is enough for all but a
// table, whose key it lacks: that one comes back as a list.
func (in *Interp) restoreContainer(sv *savedVar) (Value, error) {
	v, err := in.readJSON(sv.Value, true)
	if err != nil {
		return Value{}, err
	}
	sh := sv.Shape
	if sh == nil {
		switch sv.Kind {
		case KSet, KQueue:
			sh = &savedShape{Kind: sv.Kind.String()}
		case KPatset:
			sh = &savedShape{Kind: sv.Kind.String(), Style: styleName(MatchGlob)}
		}
	}
	return in.reshape(v, sh)
}

// reshape makes of v, as read from JSON, the container sh describes.
func (in *Interp) reshape(v Value, sh *savedShape) (Value, error) {
	if sh == nil {
		return v, nil
	}
	want := KList
	if sh.Kind == KMap.String() {
		want = KMap
	}
	if v.kind != want {
		return Value{}, errShape
	}
	es := v.obj().Read().Entries()
	if sh.Kind == KPatset.String() {
		return in.restorePatset(es, sh.Style)
	}
	for i := range es {
		at := es[i].Key
		if want == KList {
			at = strconv.Itoa(i)
		}
		if item := sh.Items[at]; item != nil {
			x, err := in.reshape(es[i].Val, item)
			if err != nil {
				return Value{}, err
			}
			key := es[i].Key
			es[i] = entryOf(key, x)
			es[i].Key = key // "" is a key too
		}
	}
	switch sh.Kind {
	case KList.String():
		return in.build(KList, nil, es)
	case KMap.String():
		return in.build(KMap, nil, es)
	case KSet.String():
		vals := make([]Value, len(es))
		for i := range es {
			vals[i] = es[i].Val
		}
		return in.newSet(vals)
	case KQueue.String():
		var meta any
		if sh.Limit != 0 {
			if sh.Limit < len(es) || sh.Limit > in.limits().Elements {
				return Value{}, errors.New("size out of range")
			}
			meta = &ringMeta{sh.Limit}
		}
		return in.build(KQueue, meta, es)
	case KTable.String():
		if sh.Key == "" {
			return Value{}, errShape
		}
		for i := range es {
			e, err := record(es[i].Val, sh.Key)
			if err != nil {
				return Value{}, err
			}
			es[i] = e
		}
		return in.build(KTable, &tableMeta{sh.Key, sh.Indexes}, es)
	}
	return Value{}, errShape
}

// restorePatset compiles the saved patterns again, each [id, style, pattern].
func (in *Interp) restorePatset(rows []entry, style string) (Value, error) {
	def, err := parseStyleArg(Str(style))
	if err != nil {
		return Value{}, err
	}
	es := make([]entry, len(rows))
	for i := range rows {
		row, err := want(rows[i].Val, KList)
		if err != nil || row.Len() != 3 {
			return Value{}, errShape
		}
		s, err := parseStyleArg(row.At(1).Val)
		if err != nil {
			return Value{}, err
		}
		if es[i], err = in.patternOf(row.At(0).Val.String(), s, row.At(2).Val.String()); err != nil {
			return Value{}, err
		}
	}
	v, err := in.build(KPatset, &patMeta{def}, es)
	if err == nil && len(es) > 0 {
		v.obj().Read().Note(1)
	}
	return v, err
}
