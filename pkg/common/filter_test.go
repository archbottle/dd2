package common

import (
	"testing"

	"github.com/stretchr/testify/require"
)

type testRule string

func (r testRule) GetRegex() string { return string(r) }

func TestSharedScan(t *testing.T) {
	m := new(SharedMatcher)
	a := NewPatternIndex([]testRule{"Chrome", "Firefox"})
	b := NewPatternIndex([]testRule{"Pixel", "Chrome", "Safari"})
	a.Register(m)
	b.Register(m)
	m.Build()
	scan := m.NewScan()
	for _, ua := range []string{"Chrome", "Chrome Pixel", "Chrome", "Firefox", "ſafari"} {
		for _, idx := range []*PatternIndex[testRule]{a, b} {
			for _, fallback := range []bool{false, true} {
				want := idx.CompiledCandidates(ua, fallback, nil)
				require.Equal(t, want, idx.CompiledCandidates(ua, fallback, scan), ua)
			}
		}
	}
	require.Len(t, scan.inputs, 4)
}

func TestModelFilter(t *testing.T) {
	patterns := []string{
		`(Chrome|Chromium)/\d+`,
		`Chrome.*Sparrow`,
		`(?<!like )iPhone(?!: Build)`,
		`(foo)\1`,
		`(longword|a).*finish`,
		`(unneeded)?(end|)`,
		`phone`,
	}
	filter := NewModelFilter(len(patterns), func(i int) string { return patterns[i] })
	for _, ua := range []string{"Chromium/99", "Chrome/99 Sparrow", "IPHONE", "foofoo", "a finish", "ſ", "phone", ""} {
		possible := filter.Possible(ua)
		for i, raw := range patterns {
			re, err := CompileRegex(WrapDeviceDetectorPattern(raw))
			require.NoError(t, err)
			match, err := re.MatchString(ua)
			require.NoError(t, err)
			if match {
				require.True(t, possible(i), "%q could match %q", raw, ua)
			}
		}
	}
	require.False(t, filter.Possible("Sparrow Chrome/99")(1))
	require.False(t, filter.Possible("Chromium/99")(2))
}

func TestFilterOverlappingSuffixes(t *testing.T) {
	patterns := make([]string, 66)
	for i := range patterns {
		patterns[i] = "absent"
	}
	patterns[31], patterns[32], patterns[65] = "Chrome", "rome", "me"
	possible := NewModelFilter(len(patterns), func(i int) string { return patterns[i] }).Possible("CHROME")
	for i, raw := range patterns {
		require.Equal(t, raw != "absent", possible(i))
	}
}
