package common

import (
	"strings"
	"sync"
)

// Generated databases have already passed compilation. Keep the original
// verifier available for Unicode, and compile it only on first use.
type deferredRegex struct {
	once sync.Once
	raw  string
	re   UniversalRegexSubmatch
	err  error
}

func (r *deferredRegex) FindStringSubmatch(s string) ([]string, error) {
	r.once.Do(func() { r.re, r.err = CompileRegexSubmatch(WrapDeviceDetectorPattern(r.raw)) })
	if r.err != nil {
		return nil, r.err
	}
	return r.re.FindStringSubmatch(s)
}

func (r *deferredRegex) MatchString(s string) (bool, error) {
	m, err := r.FindStringSubmatch(s)
	return m != nil, err
}

// A literal followed by a terminal numeric version capture needs neither
// backtracking nor a general-purpose capture engine.
type linearRegex struct {
	fallback *deferredRegex
	literal  string
	version  string
}

func (c FactoryConfig) CompileRule(raw string) (UniversalRegexSubmatch, error) {
	if c.RegexMode != Auto || c.Shared == nil || c.Shared.Database == nil || !c.Shared.Database.loading {
		return NewRegexCompiler(c.RegexMode).CompileSubmatch(WrapDeviceDetectorPattern(raw))
	}
	fallback := &deferredRegex{raw: raw}
	literal, version, hasCapture := strings.Cut(raw, "(")
	if literal == "" || !ascii(literal) || strings.ContainsAny(literal, `\.[]{}*+?^$|)`) {
		return fallback, nil
	}
	if hasCapture {
		switch version {
		case `[\d.]+)`, `[.\d]+)`, `\d+[.\d]+)`, `\d+\.[.\d]+)`, `\d+\.[\.\d]+)`, `\d+)`:
		default:
			return fallback, nil
		}
	}
	return &linearRegex{fallback, literal, version}, nil
}

func (r *linearRegex) MatchString(s string) (bool, error) {
	m, err := r.FindStringSubmatch(s)
	return m != nil, err
}

func (r *linearRegex) FindStringSubmatch(s string) ([]string, error) {
	if !ascii(s) {
		return r.fallback.FindStringSubmatch(s)
	}
	// Preserve the full-match span, including the first matching prefix
	// from WrapDeviceDetectorPattern, not just the captured value.
	if m := r.match(s, 0, 0); m != nil {
		return m, nil
	}
	for i := 0; i+len(r.literal) < len(s); i++ {
		c := s[i]
		switch {
		case c == 's' || c == 'S':
			if i+5 <= len(s) && strings.EqualFold(s[i:i+5], "sprd-") {
				if m := r.match(s, i, i+5); m != nil {
					return m, nil
				}
			}
		case c == 'm' || c == 'M':
			if i+3 <= len(s) && strings.EqualFold(s[i:i+3], "mz-") {
				if m := r.match(s, i, i+3); m != nil {
					return m, nil
				}
			}
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-':
			continue
		default:
			if c != '_' {
				if m := r.match(s, i, i+1); m != nil {
					return m, nil
				}
			}
			if s[i+1] == '_' {
				if m := r.match(s, i, i+2); m != nil {
					return m, nil
				}
			}
		}
	}
	return nil, nil
}

func (r *linearRegex) match(s string, start, at int) []string {
	v := at + len(r.literal)
	if v > len(s) || !strings.EqualFold(s[at:v], r.literal) {
		return nil
	}
	if r.version == "" {
		return []string{s[start:v]}
	}
	end := v
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if r.version == `\d+)` {
		if end == v {
			return nil
		}
	} else {
		minEnd := v + 1
		if strings.HasPrefix(r.version, `\d+`) {
			if end == v {
				return nil
			}
			minEnd = v + 2
			if strings.HasPrefix(r.version, `\d+\.`) {
				if end == len(s) || s[end] != '.' {
					return nil
				}
				minEnd = end + 2
			}
		}
		for end < len(s) && (s[end] == '.' || s[end] >= '0' && s[end] <= '9') {
			end++
		}
		if end < minEnd {
			return nil
		}
	}
	return []string{s[start:end], s[v:end]}
}
