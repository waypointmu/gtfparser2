package bundle

import (
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
)

// Build makes a bundle. The same manifest and files give the same bytes.
func Build(m Manifest, files map[string][]byte) ([]byte, error) {
	return build(m, 0, files, nil)
}

// BuildCompiled makes a bundle in which the files named in code are held as
// that code, of instruction set isa, and the rest as source.
func BuildCompiled(m Manifest, isa uint16, files, code map[string][]byte) ([]byte, error) {
	return build(m, isa, files, code)
}

func build(m Manifest, isa uint16, files, code map[string][]byte) ([]byte, error) {
	m.Requires = slices.Clone(m.Requires)
	slices.Sort(m.Requires)
	if err := m.check(); err != nil {
		return nil, err
	}
	if _, ok := files[m.Entry]; !ok {
		return nil, fmt.Errorf("no entry file %q", m.Entry)
	}
	if len(files) > MaxFiles {
		return nil, errors.New("too many files")
	}
	le := binary.LittleEndian
	str := func(b []byte, s string) []byte { return append(le.AppendUint16(b, uint16(len(s))), s...) }

	manifest := str(str(str(nil, m.Name), m.Version), m.Entry)
	manifest = le.AppendUint32(manifest, uint32(len(m.Requires)))
	for _, f := range m.Requires {
		manifest = str(manifest, f)
	}
	paths := slices.Sorted(maps.Keys(files))
	list := le.AppendUint32(nil, uint32(len(paths)))
	total := 0
	for _, p := range paths {
		if err := CheckPath(p); err != nil {
			return nil, err
		}
		list = str(list, p)
		if len(files[p]) > MaxFileSize {
			return nil, fmt.Errorf("%s: file too large", p)
		}
		total += len(files[p])
	}
	if total > MaxTotal || len(list) > maxMeta {
		return nil, errors.New("library too large")
	}

	n := len(paths) + 2
	table := make([]byte, 0, n*entrySize)
	var body bytes.Buffer
	add := func(kind byte, id uint32, raw, stored []byte) {
		table = append(table, kind, 0, 0, 0)
		table = le.AppendUint32(table, id)
		table = le.AppendUint64(table, uint64(headerSize+n*entrySize+body.Len()))
		table = le.AppendUint64(table, uint64(len(raw)))
		table = le.AppendUint64(table, uint64(len(stored)))
		sum := sha256.Sum256(raw)
		table = append(table, sum[:]...)
		body.Write(stored)
	}
	add(kindManifest, noFile, manifest, manifest)
	add(kindFiles, noFile, list, list)
	for i, p := range paths {
		kind, data := byte(kindSource), files[p]
		if c, ok := code[p]; ok {
			if len(c) > MaxFileSize {
				return nil, fmt.Errorf("%s: code too large", p)
			}
			kind, data = kindCompiled, c
		}
		var z bytes.Buffer
		w, err := flate.NewWriter(&z, flate.BestCompression)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(data); err != nil {
			return nil, err
		}
		if err := w.Close(); err != nil {
			return nil, err
		}
		add(kind, uint32(i), data, z.Bytes())
	}

	out := append([]byte(nil), magic...)
	out = le.AppendUint16(out, formatVersion)
	out = le.AppendUint16(out, isa)
	out = le.AppendUint32(out, 0)
	out = le.AppendUint32(out, uint32(n))
	out = append(append(out, table...), body.Bytes()...)
	if len(out) > MaxSize {
		return nil, errors.New("bundle too large")
	}
	return out, nil
}

// Collect reads the script files (*.tf) of a folder and those below it, and
// any other file named in extra. Files and folders starting with "." are left
// out; a link or other special file among the chosen ones is refused.
func Collect(fsys fs.FS, extra ...string) (map[string][]byte, error) {
	files := map[string][]byte{}
	total := 0
	read := func(p string) error {
		f, err := fsys.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() || st.Size() > MaxFileSize {
			return fmt.Errorf("%s: not a regular file of usable size", p)
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		if total += len(data); total > MaxTotal || len(files) >= MaxFiles {
			return errors.New("library too large")
		}
		files[p] = data
		return nil
	}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case p != "." && strings.HasPrefix(d.Name(), "."):
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		case d.IsDir() || path.Ext(p) != ".tf":
			return nil
		case !d.Type().IsRegular():
			return fmt.Errorf("%s: not a regular file", p)
		}
		return read(p)
	})
	for _, p := range extra {
		if err == nil {
			err = read(p)
		}
	}
	return files, err
}
