package common

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"io"
	"math/bits"
	"slices"
	"strings"
)

// Flat, pointer-free trie rows. Edges and terminal rule IDs occupy
// consecutive spans delimited by the next row (including a sentinel).
type row struct{ Fail, Edge, Output uint32 }
type table struct {
	Digest  [32]byte
	Rows    []row
	Labels  []byte
	Targets []uint32
	Outputs []uint32
	Initial bitset
	Rules   []machine
}

func (t *table) search(hits bitset, text string) {
	var pos uint32
	for i := 0; i < len(text); i++ {
		for {
			r := t.Rows[pos]
			at := bytes.IndexByte(t.Labels[r.Edge:t.Rows[pos+1].Edge], text[i])
			if at >= 0 {
				pos = t.Targets[int(r.Edge)+at]
				break
			}
			if pos == 0 {
				break
			}
			pos = r.Fail
		}
		for _, id := range t.Outputs[t.Rows[pos].Output:t.Rows[pos+1].Output] {
			hits.set(int(id))
		}
	}
}

func (t *table) verify(hits bitset, offset int, text string, starts []int) {
	// regexp2 and Go disagree on vertical tab in \s.
	if strings.IndexByte(text, '\v') >= 0 {
		return
	}
	var local [64]int
	if starts == nil {
		starts = boundaries(local[:0], text)
	}
	var available uint64
	for _, i := range starts {
		if i < len(text) {
			available |= 1 << (text[i] & 63)
		}
	}
	for j, w := range hits {
		for mask := w & even; mask != 0; mask &= mask - 1 {
			bit := bits.TrailingZeros64(mask)
			if !t.Rules[offset+32*j+bit/2].possible(text, starts, available) {
				hits[j] &^= 1 << bit
			}
		}
	}
}

func pack(f *literalFilter, pattern func(int) string) *table {
	t := &table{Initial: f.initial, Rules: make([]machine, len(f.checks))}
	for i := range t.Rules {
		t.Rules[i] = compileMachine(pattern(i))
	}
	for _, s := range f.nodes {
		t.Rows = append(t.Rows, row{uint32(s.fail), uint32(len(t.Labels)), uint32(len(t.Outputs))})
		start := len(t.Labels)
		for c := range s.next {
			t.Labels = append(t.Labels, c)
		}
		slices.Sort(t.Labels[start:])
		for _, c := range t.Labels[start:] {
			t.Targets = append(t.Targets, uint32(s.next[c]))
		}
		for _, id := range s.output {
			t.Outputs = append(t.Outputs, uint32(id))
		}
	}
	t.Rows = append(t.Rows, row{0, uint32(len(t.Labels)), uint32(len(t.Outputs))})
	return t
}

// ErrStaleDatabase means the database was compiled from rules other than
// the ones in this build of dd2, e.g. by a different library version.
var ErrStaleDatabase = errors.New("matcher database was compiled from different rules; recompile it with detector.CompileDatabase or go run github.com/archbottle/dd2/cmd/compile")

// Database contains one filter per large model group and one shared filter.
// The digest includes rule order: an old database must never select new IDs.
type Database struct {
	tables  []*table
	loading bool
	next    int
	err     error
}

func (db *Database) filter(n int, pattern func(int) string, priority bool) *literalFilter {
	hash := sha256.New()
	if priority {
		hash.Write([]byte{1})
	}
	var length [8]byte
	for i := range n {
		s := pattern(i)
		binary.LittleEndian.PutUint64(length[:], uint64(len(s)))
		hash.Write(length[:])
		io.WriteString(hash, s)
	}
	digest := [32]byte(hash.Sum(nil))
	if !db.loading {
		t := pack(buildFilter(n, pattern, priority), pattern)
		t.Digest = digest
		db.tables = append(db.tables, t)
		return &literalFilter{packed: t, initial: t.Initial}
	}
	if db.next >= len(db.tables) || db.tables[db.next].Digest != digest {
		db.err = ErrStaleDatabase
		return nil
	}
	t := db.tables[db.next]
	db.next++
	return &literalFilter{packed: t, initial: t.Initial}
}

func (db *Database) Write(w io.Writer) error {
	z := gzip.NewWriter(w)
	if err := gob.NewEncoder(z).Encode(db.tables); err != nil {
		return err
	}
	return z.Close()
}

func LoadDatabase(data []byte) (*Database, error) {
	z, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer z.Close()
	db := &Database{loading: true}
	if err := gob.NewDecoder(z).Decode(&db.tables); err != nil {
		return nil, err
	}
	if _, err := io.Copy(io.Discard, z); err != nil {
		return nil, err
	}
	return db, nil
}
