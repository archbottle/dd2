package common

import (
	"encoding/binary"
	"regexp/syntax"
	"slices"
	"strings"
)

// Each rule has a small alphabet: bytes accepted by exactly the same rune
// instructions share a column. States 0 and 1 mean reject and verify.
type machine struct {
	// StartBytes is a conservative bitmap of possible first bytes. Folding
	// ASCII into 64 bits may admit extra starts, never reject a real one.
	StartBytes uint64
	Class      [128]byte
	Width      uint16
	Restart    uint16
	Next       []uint16
}

// The boundary wrapper can only end at the start of input or after a
// non-alphanumeric. All rules for an input share these possible starts.
func boundaries(dst []int, text string) []int {
	dst = append(dst, 0)
	for i := 0; i < len(text); i++ {
		c := text[i]
		if !('a' <= c && c <= 'z') && !('0' <= c && c <= '9') {
			dst = append(dst, i+1)
		}
		if len(dst) >= 4096 {
			break
		}
	}
	return dst
}

// On budget exhaustion, let the original engine handle the rule.
func (m *machine) possible(s string, starts []int, available uint64) bool {
	if m.Width == 0 || len(starts) >= 4096 {
		return true
	}
	if m.StartBytes != 0 && m.StartBytes&available == 0 {
		return false
	}
	budget := 4096
	for _, i := range starts {
		state := uint16(2)
		if i > 0 {
			state = m.Restart
			if state == 0 {
				break
			}
			if state == 1 {
				return true
			}
		}
		for j := i; j < len(s); j++ {
			state = m.Next[int(state-2)*int(m.Width)+int(m.Class[s[j]])]
			if state == 0 {
				break
			}
			budget--
			if state == 1 || budget == 0 {
				return true
			}
		}
	}
	return false
}

func compileMachine(raw string) machine {
	if raw == "" || !ascii(raw) {
		return machine{}
	}
	body := strings.ReplaceAll(raw, "/", `\/`)
	re, err := syntax.Parse("(?i)"+body, syntax.Perl)
	if err != nil {
		// Lookarounds consume no input. Drop their constraints entirely.
		body = relaxAssertions(body, true)
		if body == "" {
			return machine{}
		}
		re, err = syntax.Parse("(?i)"+body, syntax.Perl)
	}
	if err != nil {
		return machine{}
	}
	prog, err := syntax.Compile(re.Simplify())
	if err != nil || len(prog.Inst) > 65535 {
		return machine{}
	}
	var m machine
	var alphabet []byte
	classes := map[string]byte{}
	signature := make([]byte, (len(prog.Inst)+7)/8)
	for c := range 128 {
		clear(signature)
		for i := range prog.Inst {
			if accepts(&prog.Inst[i], byte(c)) {
				signature[i/8] |= 1 << (i % 8)
			}
		}
		id, ok := classes[string(signature)]
		if !ok {
			id = byte(len(alphabet))
			classes[string(signature)] = id
			alphabet = append(alphabet, byte(c))
		}
		m.Class[c] = id
	}
	m.Width = uint16(len(alphabet))

	// Subset construction. Ignore assertions and capture boundaries,
	// broadening the language. Cap growth even for pathological regexes.
	var states [][]uint32
	ids := map[string]uint16{}
	seen := make([]uint32, len(prog.Inst))
	var generation uint32
	var stack, active []uint32
	var key []byte
	intern := func(atStart bool) uint16 {
		generation++
		active = active[:0]
		for len(stack) > 0 {
			pc := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[pc] == generation {
				continue
			}
			seen[pc] = generation
			inst := &prog.Inst[pc]
			switch inst.Op {
			case syntax.InstMatch:
				return 1
			case syntax.InstFail:
			case syntax.InstAlt, syntax.InstAltMatch:
				stack = append(stack, inst.Out, inst.Arg)
			case syntax.InstEmptyWidth:
				if atStart || syntax.EmptyOp(inst.Arg)&syntax.EmptyBeginText == 0 {
					stack = append(stack, inst.Out)
				}
			case syntax.InstNop, syntax.InstCapture:
				stack = append(stack, inst.Out)
			default:
				active = append(active, pc)
			}
		}
		if len(active) == 0 {
			return 0
		}
		slices.Sort(active)
		key = key[:0]
		for _, pc := range active {
			key = binary.LittleEndian.AppendUint16(key, uint16(pc))
		}
		if id, ok := ids[string(key)]; ok {
			return id
		}
		if len(states) >= 8192 || len(states)*len(alphabet) >= 350000 {
			return 1
		}
		id := uint16(len(states) + 2)
		states = append(states, slices.Clone(active))
		ids[string(key)] = id
		return id
	}
	stack = append(stack, uint32(prog.Start))
	if intern(true) != 2 {
		return machine{}
	}
	stack = append(stack[:0], uint32(prog.Start))
	m.Restart = intern(false)
	for i := 0; i < len(states); i++ {
		for _, c := range alphabet {
			stack = stack[:0]
			for _, pc := range states[i] {
				inst := &prog.Inst[pc]
				if accepts(inst, c) {
					stack = append(stack, inst.Out)
				}
			}
			m.Next = append(m.Next, intern(false))
		}
	}
	// Restart 1 accepts without consuming a byte, so leave the mask disabled.
	if m.Restart != 1 {
		for c, class := range m.Class {
			if m.Next[class] != 0 || m.Restart >= 2 && m.Next[int(m.Restart-2)*int(m.Width)+int(class)] != 0 {
				m.StartBytes |= 1 << (c & 63)
			}
		}
	}
	return m
}

func accepts(inst *syntax.Inst, c byte) bool {
	switch inst.Op {
	case syntax.InstRune, syntax.InstRune1:
		// The shared input is lowercase, even inside (?-i:...) groups.
		return inst.MatchRune(rune(c)) || (c >= 'a' && c <= 'z' && inst.MatchRune(rune(c-'a'+'A')))
	case syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
		return true
	}
	return false
}
