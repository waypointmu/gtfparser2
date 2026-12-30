package bundle

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"testing"
	"testing/fstest"
)

func sample(t testing.TB) []byte {
	t.Helper()
	data, err := Build(Manifest{Name: "lib", Version: "1", Entry: "main.tf"}, map[string][]byte{
		"main.tf":     []byte("/load sub/x.tf\n"),
		"sub/x.tf":    []byte("/def x=/echo x\n"),
		"sub/none.tf": nil,
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// readAll uses everything a bundle offers.
func readAll(b *Bundle) error {
	for _, f := range b.Files() {
		if _, err := b.Source(f.Path); err != nil {
			return err
		}
	}
	return nil
}

func TestRoundTrip(t *testing.T) {
	data := sample(t)
	if !bytes.Equal(data, sample(t)) {
		t.Error("the same input gave different bytes")
	}
	b, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if m := b.Manifest(); m.Name != "lib" || m.Version != "1" || m.Entry != "main.tf" {
		t.Errorf("manifest %+v", m)
	}
	if got, err := b.Source("sub/x.tf"); err != nil || string(got) != "/def x=/echo x\n" {
		t.Errorf("source %q %v", got, err)
	}
	if _, err := b.Source("no.tf"); err == nil {
		t.Error("a missing file was read")
	}
	if err := readAll(b); err != nil {
		t.Error(err)
	}
}

func TestDamage(t *testing.T) {
	data := sample(t)
	for i := range data {
		if _, err := Parse(data[:i]); err == nil {
			t.Errorf("cut at %d accepted", i)
		}
		// Every byte is checked by something, but for the unused
		// instruction set number.
		for _, flip := range []byte{1, 0x80} {
			bad := bytes.Clone(data)
			bad[i] ^= flip
			b, err := Parse(bad)
			if err == nil {
				err = readAll(b)
			}
			if err == nil && i != 6 && i != 7 {
				// A DEFLATE stream has padding bits that mean nothing.
				if i < headerSize+5*entrySize {
					t.Errorf("flip of byte %d accepted", i)
				}
			}
		}
	}
	if _, err := Parse(append(bytes.Clone(data), 0)); err == nil {
		t.Error("trailing byte accepted")
	}
}

func TestHostile(t *testing.T) {
	for _, p := range []string{"../x.tf", "/x.tf", "a//b", "a/./b", "c:x", `a\b`, "a\nb", "~x", ".", ""} {
		if _, err := Build(Manifest{Name: "lib", Entry: "m.tf"}, map[string][]byte{"m.tf": nil, p: nil}); err == nil {
			t.Errorf("path %q accepted", p)
		}
	}
	for _, n := range []string{"", "c", "a:b", "a/b", "..", "-x", "a b"} {
		if CheckName(n) == nil {
			t.Errorf("name %q accepted", n)
		}
	}
	// A source that unpacks to more than it says.
	data := sample(t)
	e := data[headerSize+2*entrySize:]
	binary.LittleEndian.PutUint64(e[16:], 3)
	sum := sha256.Sum256([]byte("/lo"))
	copy(e[32:], sum[:])
	b, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Source("main.tf"); err == nil {
		t.Error("a longer stream was accepted")
	}
	// A declared size past the limit is refused before anything is made.
	binary.LittleEndian.PutUint64(e[16:], 1<<62)
	if _, err := Parse(data); err == nil {
		t.Error("huge size accepted")
	}
}

func TestCollect(t *testing.T) {
	files, err := Collect(fstest.MapFS{
		"a.tf":       {Data: []byte("a")},
		"d/b.tf":     {Data: []byte("b")},
		".c.tf":      {Data: []byte("c")},
		".git/d.tf":  {Data: []byte("d")},
		"d/note.txt": {Data: []byte("n")},
		"help.txt":   {Data: []byte("h")},
	}, "help.txt")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || files["d/b.tf"] == nil || files["help.txt"] == nil {
		t.Errorf("collected %v", files)
	}
}

// FuzzParse: no input may panic, hang or unpack past the limits.
func FuzzParse(f *testing.F) {
	data := sample(f)
	f.Add(data)
	f.Add(data[:headerSize])
	f.Add([]byte("GTFX"))
	f.Fuzz(func(t *testing.T, data []byte) {
		b, err := Parse(data)
		if err != nil {
			return
		}
		total := 0
		for _, fi := range b.Files() {
			if src, err := b.Source(fi.Path); err == nil {
				total += len(src)
			}
		}
		if total > MaxTotal {
			t.Fatalf("unpacked %d", total)
		}
	})
}

// FuzzRehash damages the unchecked parts behind good checksums, so the fuzzer
// reaches the decoders.
func FuzzRehash(f *testing.F) {
	f.Add([]byte("\x03\x00lib\x00\x00\x04\x00m.tf\x00\x00\x00\x00"), []byte("\x01\x00\x00\x00\x04\x00m.tf"), []byte{3, 0})
	f.Fuzz(func(t *testing.T, manifest, list, source []byte) {
		le := binary.LittleEndian
		out := le.AppendUint32(le.AppendUint32(le.AppendUint32([]byte("GTFX"), formatVersion), 0), 3)
		off := headerSize + 3*entrySize
		for i, s := range [][]byte{manifest, list, source} {
			kind, id := byte(i+1), uint32(noFile)
			if i == 2 {
				id = 0
			}
			out = le.AppendUint32(append(out, kind, 0, 0, 0), id)
			out = le.AppendUint64(le.AppendUint64(le.AppendUint64(out, uint64(off)), uint64(len(s))), uint64(len(s)))
			sum := sha256.Sum256(s)
			out = append(out, sum[:]...)
			off += len(s)
		}
		b, err := Parse(append(append(append(out, manifest...), list...), source...))
		if err != nil {
			return
		}
		for _, fi := range b.Files() {
			b.Source(fi.Path)
		}
	})
}
