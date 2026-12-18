package common

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGeneratedFilter(t *testing.T) {
	rules := []testRule{`Chrome(?!book)`, `(?<!like )iPhone`, `^Foo|Bar$`, `(?:Samsung|Pixel)[ _]([0-9]+)`, `(?=abc)abc`, `(foo)\1`, `(?-i:Case)`, `Safari`}
	var data bytes.Buffer
	builder := new(Database)
	build := func(db *Database, rules []testRule) (*SharedMatcher, *PatternIndex[testRule], error) {
		m := &SharedMatcher{Database: db}
		idx := NewPatternIndex(rules)
		idx.Register(m)
		return m, idx, m.Build()
	}
	_, _, err := build(builder, rules)
	require.NoError(t, err)
	require.NoError(t, builder.Write(&data))
	db, err := LoadDatabase(data.Bytes())
	require.NoError(t, err)
	m, idx, err := build(db, rules)
	require.NoError(t, err)
	for _, ua := range []string{"Chrome/123", "iPhone", "Foo", "Pixel_9", "SPR D Bar", "sprd-Samsung 10", "MZ-Chrome", ";_iPhone", "abc", "foofoo", "Case", "ſafari", strings.Repeat(";", 4096) + "Chrome"} {
		scan := m.NewScan()
		got := idx.CompiledCandidates(ua, true, scan)
		for _, rule := range rules {
			re, err := CompileRegex(WrapDeviceDetectorPattern(string(rule)))
			require.NoError(t, err)
			match, err := re.MatchString(ua)
			require.NoError(t, err)
			if match {
				require.Contains(t, got, rule, ua)
			}
		}
		scan.Release()
	}
	db, err = LoadDatabase(data.Bytes())
	require.NoError(t, err)
	_, _, err = build(db, rules[1:])
	require.ErrorContains(t, err, "go generate")
}

func TestGeneratedCaptures(t *testing.T) {
	cfg := FactoryConfig{Shared: &SharedMatcher{Database: &Database{loading: true}}}
	for _, suffix := range []string{"", `(\d+)`, `(\d+[.\d]+)`, `([\d.]+)`, `(\d+\.[\.\d]+)`} {
		raw := "App/" + suffix
		fast, err := cfg.CompileRule(raw)
		require.NoError(t, err)
		require.IsType(t, &linearRegex{}, fast)
		original, err := CompileRegexSubmatch(WrapDeviceDetectorPattern(raw))
		require.NoError(t, err)
		for _, prefix := range []string{"", "x", "-", "_", "__", ";_", "sprd-", "mz-", "ą ", "👀"} {
			for _, version := range []string{"", "1", "12", "1.", "1..", "1.2.3", "..4x", "123x"} {
				ua := prefix + "aPP/" + version + "; App/4.5"
				want, err := original.FindStringSubmatch(ua)
				require.NoError(t, err)
				got, err := fast.FindStringSubmatch(ua)
				require.NoError(t, err)
				require.Equal(t, want, got, "%s: %s", raw, ua)
			}
		}
	}
}
