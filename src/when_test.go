package main

import "testing"

// A page's `when` of several parts: all of them, each as it stands by itself
func TestAPageThereWhileSeveralControlsSaySo(t *testing.T) {
	u := &surface{vals: map[string]string{}}
	cm := &compMeta{Params: map[string]*paramMeta{"kind": {Key: "kind", Type: "enum", Options: []string{"Curved", "Straight", "Drawn"}}, "hand": {Key: "hand", Type: "int", Min: 1, Max: 18}}}
	var p position
	w := &ovWhen{key: "kind", val: "Drawn", and: &ovWhen{key: "hand", val: "12", not: true}}
	for _, c := range []struct {
		kind, hand string
		want       bool
	}{{"2", "11", true}, {"Drawn", "3", true}, {"2", "12", false}, {"0", "11", false}, {"Curved", "12", false}} {
		u.vals[u.valKey(p, "kind")], u.vals[u.valKey(p, "hand")] = c.kind, c.hand
		if got := u.whenHolds(p, cm, w); got != c.want {
			t.Errorf("kind %s, hand %s: %v, want %v", c.kind, c.hand, got, c.want)
		}
	}
}
