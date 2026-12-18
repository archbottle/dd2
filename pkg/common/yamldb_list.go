package common

// YAMLListDB is a small helper for parsers whose DB is a YAML sequence (list) of entries.
// It centralizes: precompiled candidate index, candidate mode, and compilation-at-init.
//
// T is typically a pointer to an entry struct (e.g. *library.Entry) that implements Pattern.
type YAMLListDB[T Pattern] struct {
	Patterns []T
	Index    *PatternIndex[T]
	Mode     CandidateMode
}

// NewYAMLListDB builds an index and optionally compiles patterns once at init.
// The compile callback may set compiled regex fields on the entry.
// In Re2Only mode, compilation failures are skipped (pattern left uncompiled) instead of failing.
func NewYAMLListDB[T Pattern](patterns []T, compile func(T, *RegexCompiler) error, opts ...FactoryOption) (*YAMLListDB[T], error) {
	cfg := ApplyFactoryOptions(opts)
	compiler := NewRegexCompiler(cfg.RegexMode)
	db := &YAMLListDB[T]{
		Patterns: patterns,
		Mode:     cfg.CandidateMode,
	}
	if len(patterns) > 0 {
		db.Index = NewRuleIndex(patterns, cfg)
	}
	if compile != nil {
		for _, p := range patterns {
			if err := compile(p, compiler); err != nil {
				// In Re2Only mode, skip patterns that can't compile instead of failing
				if cfg.RegexMode == Re2Only {
					continue
				}
				return nil, err
			}
		}
	}
	return db, nil
}

// Candidates returns ordered candidates for a UA, following the configured mode.
func (db *YAMLListDB[T]) Candidates(ua string) []T {
	return db.CandidatesForScan(ua, nil)
}

func (db *YAMLListDB[T]) CandidatesForScan(ua string, scan *Scan) []T {
	if db == nil {
		return nil
	}
	return CandidatesForScan(db.Patterns, db.Index, ua, db.Mode, scan)
}
