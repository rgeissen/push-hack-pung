package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// soundsOf: the names of the player's presets of a module, as its list shows them
func soundsOf(d *dep, module string) string {
	list, _ := d.h.sounds.store.List(module)
	var n []string
	for _, s := range list {
		n = append(n, s.Name)
	}
	slices.Sort(n)
	return strings.Join(n, ", ")
}

func renameWorld(t *testing.T) (pad, push, phone *dep) {
	peerWorld(t)
	pad, push, phone = newDep(t, "iPad", false), newDep(t, "Push", true), newDep(t, "Phone", false)
	for _, d := range []*dep{pad, push, phone} {
		d.h.sounds.store.onMoved = d.h.presetMoved
		d.h.sounds.store.onRenamed = d.h.colls.renamed
	}
	register(t, []*dep{pad, push, phone})
	return pad, push, phone
}

func saveSound(t *testing.T, d *dep, name, state string) {
	t.Helper()
	if _, err := d.h.sounds.store.SaveAs("braids", name, state, nil); err != nil {
		t.Fatal(err)
	}
	d.pl.sync.kick()
}

// A sound saved on an iPad and named a moment later stands under its new name alone on every other deployment, also on one that hears of
// it through another. It stood there under both (the owner's phone, 2026-12-30).
func TestASoundWithAnotherNameHasItEverywhere(t *testing.T) {
	pad, push, phone := renameWorld(t)
	saveSound(t, pad, "HS Black Fuzz", `{"cutoff":0.5}`)
	saveSound(t, pad, "Stays", `{"cutoff":0.1}`)
	eventually(t, "the phone has both", func() bool { return soundsOf(phone, "braids") == "HS Black Fuzz, Stays" })
	push.h.sounds.store.Update("braids", func(ix *soundIndex) { //nolint:errcheck
		ix.Favourites = append(ix.Favourites, soundRef{Source: "user", Name: "HS Black Fuzz"})
	})

	if _, err := pad.h.sounds.store.Rename("braids", "HS Black Fuzz", "MyFuzz"); err != nil {
		t.Fatal(err)
	}
	for _, d := range []*dep{push, phone} {
		eventually(t, d.name+" has the new name alone", func() bool { return soundsOf(d, "braids") == "MyFuzz, Stays" })
	}
	if f := push.h.sounds.store.Index("braids").Favourites; len(f) != 1 || f[0].Name != "MyFuzz" {
		t.Errorf("the favourite is %v", f)
	}
	// named again, on another deployment; and then its first name back: everywhere the same, and it stays so
	push.h.sounds.store.Rename("braids", "MyFuzz", "Third") //nolint:errcheck
	for _, d := range []*dep{pad, phone} {
		eventually(t, d.name+" has the third name", func() bool { return soundsOf(d, "braids") == "Stays, Third" })
	}
	pad.h.sounds.store.Rename("braids", "Third", "HS Black Fuzz") //nolint:errcheck
	for _, d := range []*dep{push, phone} {
		eventually(t, d.name+" has the first name again", func() bool { return soundsOf(d, "braids") == "HS Black Fuzz, Stays" })
	}
	never(t, 700*time.Millisecond, "a name before came back", func() bool {
		return soundsOf(pad, "braids") != "HS Black Fuzz, Stays" || soundsOf(push, "braids") != "HS Black Fuzz, Stays" || soundsOf(phone, "braids") != "HS Black Fuzz, Stays"
	})
}

// What was edited here under the old name is nobody's to remove, a sound saved again under the old name stays, and a deletion
// is still no other deployment's.
func TestARenameElsewhereTakesNoWorkAway(t *testing.T) {
	pad, push, phone := renameWorld(t)
	saveSound(t, pad, "Bass", `{"cutoff":0.5}`)
	eventually(t, "the phone has it", func() bool { return soundsOf(phone, "braids") == "Bass" })
	// the phone's own edit and the rename meet
	if err := phone.h.sounds.store.Save("braids", "Bass", `{"cutoff":0.9}`, nil); err != nil {
		t.Fatal(err)
	}
	pad.h.sounds.store.Rename("braids", "Bass", "Deep Bass") //nolint:errcheck
	// (the Push hears the rename or the phone's edit first: it has the new name either way)
	eventually(t, "the Push has the new name", func() bool { return strings.HasSuffix(soundsOf(push, "braids"), "Deep Bass") })
	eventually(t, "the phone has the new one too", func() bool { return strings.Contains(soundsOf(phone, "braids"), "Deep Bass") })
	never(t, 500*time.Millisecond, "the phone's edit went", func() bool { return !strings.HasPrefix(soundsOf(phone, "braids"), "Bass") })
	if raw := readOwn(phone, filepath.Join("presets", "braids", "Bass.json")); !strings.Contains(raw, "0.9") {
		t.Fatalf("the phone's edit is %s", raw)
	}

	// deleted on the iPad: the others keep it, as before
	saveSound(t, pad, "Lead", `{"cutoff":0.2}`)
	eventually(t, "the Push has Lead", func() bool { return strings.Contains(soundsOf(push, "braids"), "Lead") })
	pad.h.sounds.store.Delete("braids", "Lead") //nolint:errcheck
	pad.pl.sync.kick()
	never(t, 500*time.Millisecond, "a deletion travelled", func() bool { return !strings.Contains(soundsOf(push, "braids"), "Lead") })
}

// What the player deleted stays deleted when the presets' folder is not there for a moment, as in the middle of an update, or comes
// back without it having been seen: it came back from the phone onto two Macs (2026-12-30). And nothing is offered or
// taken for removed meanwhile.
func TestWhatWasDeletedStaysDeletedWhenTheFolderWasAway(t *testing.T) {
	pad, push, phone := renameWorld(t)
	saveSound(t, pad, "Old", `{"cutoff":0.5}`)
	saveSound(t, pad, "Kept", `{"cutoff":0.1}`)
	eventually(t, "all have both", func() bool {
		return soundsOf(phone, "braids") == "Kept, Old" && soundsOf(push, "braids") == "Kept, Old"
	})
	push.h.sounds.store.Delete("braids", "Old") //nolint:errcheck
	push.pl.sync.scan()
	root := push.h.sounds.store.root
	if err := os.Rename(root, root+".away"); err != nil {
		t.Fatal(err)
	}
	push.pl.sync.scan()
	time.Sleep(150 * time.Millisecond)
	if err := os.Rename(root+".away", root); err != nil {
		t.Fatal(err)
	}
	push.pl.sync.scan()
	push.pl.sync.wakeUp()
	never(t, 1200*time.Millisecond, "the deleted one came back", func() bool { return strings.Contains(soundsOf(push, "braids"), "Old") })
	if got := soundsOf(push, "braids"); got != "Kept" {
		t.Fatalf("the Push has %q", got)
	}
}
