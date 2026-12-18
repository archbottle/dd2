package common

import (
	"math/bits"
	"regexp/syntax"
	"slices"
	"strings"
)

// atoms returns alternatives, at least one of which must occur on a match.
// nil means no safe restriction. For concatenation choose the most selective
// child by its shortest literal; an alternation needs every branch covered.
func (c condition) atoms() []string {
	if c.literal != "" {
		if len(c.literal) < 2 {
			return nil
		}
		return []string{c.literal}
	}
	if !c.any {
		var best []string
		score := 0
		for _, sub := range c.children {
			a := sub.atoms()
			if len(a) == 0 {
				continue
			}
			n := len(a[0])
			for _, s := range a {
				n = min(n, len(s))
			}
			if n > score {
				best, score = a, n
			}
		}
		return best
	}
	var all []string
	for _, sub := range c.children {
		a := sub.atoms()
		if len(a) == 0 {
			return nil
		}
		all = append(all, a...)
	}
	return all
}

func ascii(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 128 {
			return false
		}
	}
	return true
}

type bitset []uint64

// For shortlisted rules, check all required literals in order. Pick the
// earliest end across alternatives to leave the longest possible suffix.
type condition struct {
	literal  string
	any      bool
	children []condition
}

func required(r *syntax.Regexp) condition {
	switch r.Op {
	case syntax.OpLiteral:
		if s := string(r.Rune); ascii(s) {
			return condition{literal: strings.ToLower(s)}
		}
	case syntax.OpPlus, syntax.OpCapture:
		return required(r.Sub[0])
	case syntax.OpRepeat:
		if r.Min > 0 {
			return required(r.Sub[0])
		}
	case syntax.OpAlternate, syntax.OpConcat:
		c := condition{any: r.Op == syntax.OpAlternate}
		for _, sub := range r.Sub {
			child := required(sub)
			if child.literal == "" && len(child.children) == 0 {
				if c.any {
					return condition{}
				}
				continue
			}
			c.children = append(c.children, child)
		}
		if len(c.children) == 1 {
			return c.children[0]
		}
		return c
	}
	return condition{}
}

func (c condition) end(s string) int {
	if c.literal != "" {
		i := strings.Index(s, c.literal)
		if i < 0 {
			return -1
		}
		return i + len(c.literal)
	}
	if c.any {
		best := -1
		for _, child := range c.children {
			if n := child.end(s); n >= 0 && (best < 0 || n < best) {
				best = n
			}
		}
		return best
	}
	pos := 0
	for _, child := range c.children {
		n := child.end(s[pos:])
		if n < 0 {
			return -1
		}
		pos += n
	}
	return pos
}

// For the common regexp2 subset, make assertions optional by adding an
// empty alternative. A successful assertion consumes no text. Reject
// ambiguous escapes, nested classes and other dialect-specific syntax.
func relaxAssertions(s string, omit bool) string {
	var b strings.Builder
	class := false
	depth, skip := 0, 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '\\':
			if i+1 == len(s) || !strings.ContainsRune(`dDsSwWbB.\/()[]{}+*?^$|:- `, rune(s[i+1])) {
				return ""
			}
			if skip == 0 {
				b.WriteByte(c)
			}
			i++
			c = s[i]
		case '[':
			if class || strings.HasPrefix(s[i:], "[]") || strings.HasPrefix(s[i:], "[^]") {
				return ""
			}
			class = true
		case ']':
			if !class {
				return ""
			}
			class = false
		case '(':
			if !class {
				depth++
			}
			if !class && strings.HasPrefix(s[i:], "(?") {
				switch {
				case strings.HasPrefix(s[i:], "(?!"), strings.HasPrefix(s[i:], "(?="):
					if omit && skip == 0 {
						skip = depth
					}
					if skip == 0 {
						b.WriteString("(?:|")
					}
					i += 2
					continue
				case strings.HasPrefix(s[i:], "(?<!"), strings.HasPrefix(s[i:], "(?<="):
					if omit && skip == 0 {
						skip = depth
					}
					if skip == 0 {
						b.WriteString("(?:|")
					}
					i += 3
					continue
				case strings.HasPrefix(s[i:], "(?:"):
				default:
					return ""
				}
			}
		case ')':
			if !class {
				depth--
				if skip != 0 && depth < skip {
					skip = 0
					b.WriteString("(?:)")
					continue
				}
			}
		}
		if skip == 0 {
			b.WriteByte(c)
		}
	}
	return b.String()
}

func (b bitset) set(i int) { b[i/64] |= 1 << (i % 64) }

// Sparse Aho-Corasick trie. Even IDs mark possible matches, odd IDs mark
// the legacy keyword hits that take precedence over fallback matches.
type state struct {
	next   map[byte]int
	fail   int
	output []int
}

type literalFilter struct {
	packed  *table
	nodes   []state
	initial bitset
	checks  []condition
}

func (f *literalFilter) add(s string, id int) {
	pos := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if f.nodes[pos].next == nil {
			f.nodes[pos].next = make(map[byte]int)
		}
		child := f.nodes[pos].next[c]
		if child == 0 {
			child = len(f.nodes)
			f.nodes[pos].next[c] = child
			f.nodes = append(f.nodes, state{})
		}
		pos = child
	}
	f.nodes[pos].output = append(f.nodes[pos].output, id)
}

func (f *literalFilter) step(pos int, c byte) int {
	for {
		if next := f.nodes[pos].next[c]; next != 0 || pos == 0 {
			return next
		}
		pos = f.nodes[pos].fail
	}
}

func buildFilter(n int, pattern func(int) string, priority bool) *literalFilter {
	f := &literalFilter{nodes: make([]state, 1), initial: make(bitset, (n+31)/32), checks: make([]condition, n)}
	for i := range n {
		raw := pattern(i)
		if priority {
			keys := ExtractKeywords(raw)
			slices.Sort(keys)
			if len(keys) == 0 {
				f.initial.set(2*i + 1)
			}
			for _, k := range keys {
				f.add(strings.ToLower(k), 2*i+1)
			}
		}
		wrapped := WrapDeviceDetectorPattern(raw)
		re, err := syntax.Parse("(?i)"+wrapped, syntax.Perl)
		if err != nil && ascii(wrapped) {
			if relaxed := relaxAssertions(wrapped, false); relaxed != "" {
				re, err = syntax.Parse("(?i)"+relaxed, syntax.Perl)
			}
		}
		var a []string
		if err == nil {
			f.checks[i] = required(re)
			a = f.checks[i].atoms()
		}
		if len(a) == 0 {
			f.initial.set(2 * i)
		}
		for _, s := range a {
			f.add(s, 2*i)
		}
	}
	var queue []int
	for _, v := range f.nodes[0].next {
		queue = append(queue, v)
	}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for c, child := range f.nodes[v].next {
			fail := f.step(f.nodes[v].fail, c)
			f.nodes[child].fail = fail
			f.nodes[child].output = append(f.nodes[child].output, f.nodes[fail].output...)
			queue = append(queue, child)
		}
	}
	return f
}

func (f *literalFilter) search(text string) bitset {
	return f.searchInto(nil, text)
}

func (f *literalFilter) searchInto(buf bitset, text string) bitset {
	hits := append(buf[:0], f.initial...)
	if f.packed != nil {
		f.packed.search(hits, text)
		return hits
	}
	pos := 0
	for i := 0; i < len(text); i++ {
		pos = f.step(pos, text[i])
		for _, id := range f.nodes[pos].output {
			hits.set(id)
		}
	}
	return hits
}

func (f *literalFilter) scan(ua string) bitset {
	text := strings.ToLower(ua)
	return f.verify(f.search(text), 0, text, ascii(ua), nil)
}

func (f *literalFilter) verify(hits bitset, offset int, text string, isASCII bool, starts []int) bitset {
	// Unicode simple folding can match ASCII literals (e.g. long s).
	// Keep keyword precedence but disable elimination for such inputs.
	if !isASCII {
		for i := range hits {
			hits[i] |= even
		}
		return hits
	}
	if f.packed != nil {
		f.packed.verify(hits, offset, text, starts)
		return hits
	}
	for j, w := range hits {
		for mask := w & even; mask != 0; mask &= mask - 1 {
			bit := bits.TrailingZeros64(mask)
			if f.checks[offset+j*32+bit/2].end(text) < 0 {
				hits[j] &^= 1 << bit
			}
		}
	}
	return hits
}

const even uint64 = 0x5555555555555555

// ModelFilter preserves the original model order within a single brand.
type ModelFilter struct{ f *literalFilter }

func NewModelFilter(n int, pattern func(int) string) *ModelFilter {
	return &ModelFilter{buildFilter(n, pattern, false)}
}

func (m *ModelFilter) Possible(ua string) func(int) bool {
	hits := m.f.scan(ua)
	return func(i int) bool { return hits[i/32]&(1<<(2*(i%32))) != 0 }
}

// CompiledCandidates is for YAML-ordered, boundary-wrapped rules only.
// Bots use just the indexed phase. Other parsers also try the remaining
// possible matches in YAML order, without repeating failed verifications.
func (idx *PatternIndex[T]) CompiledCandidates(ua string, fallback bool, scan *Scan) []T {
	if scan != nil && scan.matcher == idx.shared {
		return idx.ordered(scan.candidates(ua, idx.offset, len(idx.allPatterns)), fallback)
	}
	idx.once.Do(func() {
		idx.filter = buildFilter(len(idx.allPatterns), func(i int) string { return idx.allPatterns[i].GetRegex() }, true)
	})
	return idx.ordered(idx.filter.scan(ua), fallback)
}

func (idx *PatternIndex[T]) ordered(hits bitset, fallback bool) []T {
	var out []T
	for phase := 0; phase < 2; phase++ {
		for j, w := range hits {
			mask := w & even
			if phase == 0 {
				mask &= w >> 1
			} else {
				mask &^= w >> 1
			}
			for mask != 0 {
				i := 32*j + bits.TrailingZeros64(mask)/2
				if i >= len(idx.allPatterns) {
					break
				}
				out = append(out, idx.allPatterns[i])
				mask &= mask - 1
			}
		}
		if !fallback {
			break
		}
	}
	return out
}

// FileCandidates preserves Matomo's first-match semantics across both keyword
// hits and fallback rules. A keyword is never a reason to reorder a rule.
func (idx *PatternIndex[T]) FileCandidates(ua string, scan *Scan) []T {
	if scan == nil || scan.matcher != idx.shared {
		idx.once.Do(func() {
			idx.filter = buildFilter(len(idx.allPatterns), func(i int) string { return idx.allPatterns[i].GetRegex() }, true)
		})
		return idx.inFileOrder(idx.filter.scan(ua))
	}
	return idx.inFileOrder(scan.candidates(ua, idx.offset, len(idx.allPatterns)))
}
func (idx *PatternIndex[T]) inFileOrder(hits bitset) []T {
	var out []T
	for j, w := range hits {
		for mask := w & even; mask != 0; mask &= mask - 1 {
			i := 32*j + bits.TrailingZeros64(mask)/2
			if i < len(idx.allPatterns) {
				out = append(out, idx.allPatterns[i])
			}
		}
	}
	return out
}
