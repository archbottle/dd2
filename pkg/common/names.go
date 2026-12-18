package common

import (
	"maps"
	"slices"
	"strings"
)

// NameIndex is built once from the browser or OS catalog.
type NameIndex struct {
	codes, families, hints map[string]string
	names                  map[string]string
}

func NormalizeHint(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	return strings.ReplaceAll(s, "_", "")
}

func NewNameIndex(names map[string]string, families map[string][]string, browser bool) *NameIndex {
	idx := &NameIndex{names: names, codes: map[string]string{}, families: map[string]string{}, hints: map[string]string{}}
	// Lowest short code wins ties, as in the ordered Client Hints search.
	keys := slices.Sorted(maps.Keys(names))
	slices.Reverse(keys)
	for _, code := range keys {
		name := names[code]
		idx.codes[strings.ToLower(name)] = code
		h := NormalizeHint(name)
		idx.hints[h] = code
		if browser {
			idx.hints[h+"browser"] = code
			idx.hints[strings.TrimSuffix(h, "browser")] = code
		}
	}
	for _, family := range slices.Sorted(maps.Keys(families)) {
		for _, code := range families[family] {
			idx.families[code] = family
		}
	}
	return idx
}

func (idx *NameIndex) Code(name string) string { return idx.codes[strings.ToLower(name)] }
func (idx *NameIndex) Hint(name string) string { return idx.hints[NormalizeHint(name)] }
func (idx *NameIndex) Family(label string) string {
	if _, ok := idx.names[label]; !ok {
		if code := idx.Code(label); code != "" && idx.names[code] == label {
			label = code
		}
	}
	return idx.families[label]
}
