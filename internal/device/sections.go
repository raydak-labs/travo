package device

import (
	"maps"
	"slices"
)

// SameSections reports whether a and b hold the same named sections in any order.
// An empty list equals an absent one.
func SameSections(a, b []Section) bool {
	if len(a) != len(b) {
		return false
	}
	byName := make(map[string]Section, len(b))
	for _, s := range b {
		byName[s.Name] = s
	}
	for _, s := range a {
		w, ok := byName[s.Name]
		if !ok || s.Type != w.Type || !maps.Equal(s.Options, w.Options) ||
			!maps.EqualFunc(nonEmpty(s.Lists), nonEmpty(w.Lists), slices.Equal[[]string]) {
			return false
		}
		delete(byName, s.Name)
	}
	return true
}

func nonEmpty(lists map[string][]string) map[string][]string {
	out := make(map[string][]string, len(lists))
	for k, v := range lists {
		if len(v) > 0 {
			out[k] = v
		}
	}
	return out
}
