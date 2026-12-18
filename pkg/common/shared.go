package common

import (
	"strings"
	"sync"
)

// SharedMatcher collects the top-level indexes during detector construction.
// After Build the automaton is immutable and shared across concurrent parses.
type SharedMatcher struct {
	Database *Database
	pool     sync.Pool
	patterns []string
	filter   *literalFilter
}

func (idx *PatternIndex[T]) Register(m *SharedMatcher) {
	if m == nil || idx == nil {
		return
	}
	// Keep each parser's two-bit rule flags in disjoint words.
	for len(m.patterns)%32 != 0 {
		m.patterns = append(m.patterns, "")
	}
	idx.shared, idx.offset = m, len(m.patterns)
	for _, p := range idx.allPatterns {
		m.patterns = append(m.patterns, p.GetRegex())
	}
}

func (m *SharedMatcher) Build() error {
	pattern := func(i int) string { return m.patterns[i] }
	if m.Database != nil {
		m.filter = m.Database.filter(len(m.patterns), pattern, true)
		if m.Database.err != nil {
			return m.Database.err
		}
	} else {
		m.filter = buildFilter(len(m.patterns), pattern, true)
	}
	m.patterns = nil
	return nil
}

func (m *SharedMatcher) Models(n int, pattern func(int) string) *ModelFilter {
	if m == nil || m.Database == nil {
		return NewModelFilter(n, pattern)
	}
	return &ModelFilter{m.Database.filter(n, pattern, false)}
}

type matchInput struct {
	ua, lower string
	ascii     bool
	hits      bitset
	starts    []int
}

// Scan belongs to one Parse call. OS and mobile rules may restore a different
// UA from hints; never apply hits from the original string to a restored one.
type Scan struct {
	matcher *SharedMatcher
	inputs  []matchInput
}

func (m *SharedMatcher) NewScan() *Scan {
	if m == nil {
		return nil
	}
	if m.Database != nil {
		if s, ok := m.pool.Get().(*Scan); ok {
			return s
		}
	}
	return &Scan{matcher: m}
}

// Release retains only bitset storage, never request strings.
func (s *Scan) Release() {
	for i := range s.inputs {
		s.inputs[i].ua = ""
		s.inputs[i].lower = ""
	}
	s.inputs = s.inputs[:0]
	s.matcher.pool.Put(s)
}

func (s *Scan) input(ua string) *matchInput {
	for i := range s.inputs {
		if s.inputs[i].ua == ua {
			return &s.inputs[i]
		}
	}
	text := strings.ToLower(ua)
	var buf bitset
	var starts []int
	if n := len(s.inputs); n < cap(s.inputs) {
		buf = s.inputs[:n+1][n].hits
		starts = s.inputs[:n+1][n].starts
	}
	if s.matcher.Database != nil {
		starts = boundaries(starts[:0], text)
	}
	s.inputs = append(s.inputs, matchInput{ua, text, ascii(ua), s.matcher.filter.searchInto(buf, text), starts})
	return &s.inputs[len(s.inputs)-1]
}

// MayContain skips standalone regexes only if every required alternative
// is absent. Unicode folding stays with the original engine.
func (s *Scan) MayContain(ua string, tokens ...string) bool {
	if s == nil || s.matcher.Database == nil {
		return true
	}
	in := s.input(ua)
	if !in.ascii {
		return true
	}
	for _, token := range tokens {
		if strings.Contains(in.lower, token) {
			return true
		}
	}
	return false
}

func (s *Scan) Lower(ua string) string {
	if s == nil {
		return strings.ToLower(ua)
	}
	return s.input(ua).lower
}

func (s *Scan) candidates(ua string, offset, n int) bitset {
	in := s.input(ua)
	hits := in.hits[offset/32 : (offset+n+31)/32]
	// The last word may include padding from alignment, never real rules
	// from another parser.
	if tail := n % 32; tail != 0 {
		hits[len(hits)-1] &= (uint64(1) << (2 * tail)) - 1
	}
	return s.matcher.filter.verify(hits, offset, in.lower, in.ascii, in.starts)
}

// UnorderedCandidates preserves FindCandidates' keyword-length and position
// precedence, with full fallback only when there were no keyword hits.
func (idx *PatternIndex[T]) UnorderedCandidates(ua string, scan *Scan) []T {
	if scan == nil || scan.matcher != idx.shared {
		if out := idx.FindCandidates(ua); len(out) > 0 {
			return out
		}
		return idx.allPatterns
	}
	hits := scan.candidates(ua, idx.offset, len(idx.allPatterns))
	for _, w := range hits {
		if w&^even != 0 {
			out := idx.ordered(hits, false)
			if len(out) > 1 {
				return idx.FindCandidates(ua)
			}
			return out
		}
	}
	return idx.ordered(hits, true)
}
