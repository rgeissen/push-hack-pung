package main

import "testing"

// TestAPlaceIsWholeOrNothing: the colours an instrument's maker gives it (push.theme({place})) are taken whole and well
// formed, or not at all: a page never draws with half a ramp.
func TestAPlaceIsWholeOrNothing(t *testing.T) {
	tones := func(c ...string) []any {
		var out []any
		for _, x := range c {
			out = append(out, x)
		}
		return out
	}
	dark, light := tones("#060D18", "#0d1a2e", "#1f3350", "#8ea6c4", "#eef4fb"), tones("#f2f6fb", "#dfe8f3", "#b9c9de", "#4a6384", "#0b1a30")
	p := placeFrom(map[string]any{"place": map[string]any{"name": "Mare", "dark": dark, "light": light}})
	if p == nil || p.Name != "Mare" || p.Dark[0] != "#060d18" || len(p.Light) != 5 {
		t.Fatalf("a whole one was not taken: %+v", p)
	}
	for name, o := range map[string]map[string]any{
		"none":            {},
		"no name":         {"place": map[string]any{"dark": dark, "light": light}},
		"four tones":      {"place": map[string]any{"name": "x", "dark": dark[:4], "light": light}},
		"one mode alone":  {"place": map[string]any{"name": "x", "dark": dark}},
		"a word for one":  {"place": map[string]any{"name": "x", "dark": tones("#060d18", "red", "#1f3350", "#8ea6c4", "#eef4fb"), "light": light}},
		"a style in one":  {"place": map[string]any{"name": "x", "dark": tones("#060d18;}", "#0d1a2e", "#1f3350", "#8ea6c4", "#eef4fb"), "light": light}},
		"a page for name": {"place": map[string]any{"name": "this is not the name of any place", "dark": dark, "light": light}},
		"not an object":   {"place": "Mare"},
	} {
		if q := placeFrom(o); q != nil {
			t.Errorf("%s: taken as %+v", name, q)
		}
	}
	q := placeFrom(map[string]any{"place": map[string]any{"name": "Duomo", "dark": dark, "light": light, "accents": map[string]any{"#FF8A1F": "#e0673f", "#3cc8e6": "green", "x": "#000000"}}})
	if q == nil || len(q.Accents) != 1 || q.Accents[0] != [2]string{"#ff8a1f", "#e0673f"} {
		t.Fatalf("its accents: the whole ones and no others: %+v", q)
	}
}
