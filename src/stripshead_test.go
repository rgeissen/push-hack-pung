package main

import "testing"

// An instrument that asks for a head has one with its control's range; one that asks for a control it does not have, or
// asks for none, has no head and loses nothing else.
func TestAnInstrumentsHead(t *testing.T) {
	const strips = `push.compartment({ id: "a", label: "A", pages: [ { label: "Main", keys: ["cut", "res"] } ] });`
	for _, c := range []struct{ file, want string }{
		{strips + `push.head({ control: "res" });`, "res"},
		{strips + `push.head({ control: "nothing" });`, ""},
		{strips, ""},
	} {
		u := segView(t, c.file)
		u.mu.Lock()
		p, cm, _ := u.currentBank()
		set := u.ov.get(u.h.modulesDir, p.Module)
		h := headOf(set, cm)
		n := len(set.compartments)
		u.mu.Unlock()
		got := ""
		if h != nil {
			if got = h.Key; h.Max <= h.Min || h.Name == "" {
				t.Errorf("the head's control: %+v", h)
			}
		}
		if got != c.want || n != 1 {
			t.Errorf("%s: head %q, want %q; %d compartments", c.file[len(strips):], got, c.want, n)
		}
	}
}
