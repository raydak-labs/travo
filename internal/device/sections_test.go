package device

import "testing"

func TestSameSections(t *testing.T) {
	zone := Section{Name: "zone", Type: "zone", Options: map[string]string{"input": "DROP"}, Lists: map[string][]string{"network": {"wan", "wwan"}}}
	rule := Section{Name: "rule", Type: "rule"}
	edited := func(edit func(*Section)) []Section {
		s := Section{Name: "zone", Type: "zone", Options: map[string]string{"input": "DROP"}, Lists: map[string][]string{"network": {"wan", "wwan"}}}
		edit(&s)
		return []Section{rule, s}
	}
	for name, tc := range map[string]struct {
		b    []Section
		want bool
	}{
		"other order":      {[]Section{rule, zone}, true},
		"empty list":       {edited(func(s *Section) { s.Lists["device"] = nil }), true},
		"missing section":  {[]Section{zone}, false},
		"repeated name":    {[]Section{zone, zone}, false},
		"other name":       {edited(func(s *Section) { s.Name = "zone2" }), false},
		"other type":       {edited(func(s *Section) { s.Type = "rule" }), false},
		"other option":     {edited(func(s *Section) { s.Options["input"] = "ACCEPT" }), false},
		"other list order": {edited(func(s *Section) { s.Lists["network"] = []string{"wwan", "wan"} }), false},
	} {
		if got := SameSections([]Section{zone, rule}, tc.b); got != tc.want {
			t.Errorf("%s: got %v", name, got)
		}
		if got := SameSections(tc.b, []Section{zone, rule}); got != tc.want {
			t.Errorf("%s, swapped: got %v", name, got)
		}
	}
}
