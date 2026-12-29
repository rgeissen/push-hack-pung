package main

// soundmaker.go: no sound without a tag (the owner, 2026-12-28: "No presets without tags allowed", after two
// instruments' factory sounds stood in the list with none). Two things make it so, for every instrument:
//
//	the maker's word for a factory sound   an instrument's module.json may say what each of its factory sounds is,
//	                                       in Live's own words: "sound_tags": {"Laguna": ["Sounds|Pad"]}. That is the
//	                                       maker's word (sndtags.go, rule 1) and is shown as such.
//	the instrument's own tags              a sound nothing else speaks for (a name that says nothing, no maker's word)
//	                                       is at least a sound of its instrument: it carries the instrument's tags
//	                                       (ableton-tags.json, or module.json's "ableton_tags" for an instrument that
//	                                       list does not name), as worked out, for the player to confirm or change.
//
// And a third, for a sound the instrument took from another's file (one that opens another maker's presets, whose files say
// "Bass:Analogue", "Bright"): it answers "sound_tags" with those words in Live's own, as a list. They are kept with
// the preset when it is saved, as its maker's word (toldTags).
//
// What an instrument WORKED OUT of a sound (its name, its numbers) is not its maker's word, and is answered apart: "sound_suggests"
// for the sound that is in it, "bank_suggests_<row>" for those of a bank. Shown as Pung's own suggestions are.
//
// "A wrong tag is worse than none" (sndtags.go) still holds: none of the three guesses anything.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// soundModuleDir: where an instrument is installed (set where the sound library is made; nil in a test that has none)
var soundModuleDir func(module string) string

type makerWord struct {
	at      time.Time
	Sounds  map[string][]string `json:"sound_tags"`
	Ableton []string            `json:"ableton_tags"`
}

var makerWords = struct {
	sync.Mutex
	m map[string]*makerWord
}{m: map[string]*makerWord{}}

// makerWordOf: what an instrument's module.json says of its sounds and of itself (read again when the file changes)
func makerWordOf(module string) *makerWord {
	if soundModuleDir == nil || module == "" {
		return nil
	}
	dir := soundModuleDir(module)
	if dir == "" {
		return nil
	}
	st, err := os.Stat(filepath.Join(dir, "module.json"))
	if err != nil {
		return nil
	}
	makerWords.Lock()
	defer makerWords.Unlock()
	if w := makerWords.m[module]; w != nil && w.at.Equal(st.ModTime()) {
		return w
	}
	w := &makerWord{at: st.ModTime()}
	if b, err := os.ReadFile(filepath.Join(dir, "module.json")); err == nil {
		_ = json.Unmarshal(b, w)
	}
	makerWords.m[module] = w
	return w
}

// toldTags: what the instrument says of the sound that is in it now ("sound_tags": a list, as text). Most say nothing.
func (lib *soundLib) toldTags(d *device) []string { return lib.answeredTags(d, "sound_tags") }

// suggestedTags: what the instrument worked out of the sound that is in it now, where its maker did not say
// ("sound_suggests"): a suggestion, shown as one, for the player to confirm or take away
func (lib *soundLib) suggestedTags(d *device) []string { return lib.answeredTags(d, "sound_suggests") }

func (lib *soundLib) answeredTags(d *device, key string) []string {
	get := d.s.Get
	if lib.stub != nil {
		get = func(k string) (string, bool) { return lib.stub.get(strings.TrimPrefix(k, d.c.component()+":")) }
	}
	v, ok := get(d.c.component() + ":" + key)
	if !ok || len(v) > 4096 {
		return nil
	}
	return saidTags(v)
}

// saidTags: a list of tags as an instrument writes it, the ones Live has and that describe a sound; nothing of what is no list
func saidTags(v string) []string {
	var in []string
	if json.Unmarshal([]byte(v), &in) != nil {
		return nil
	}
	return cleanTags(in)
}

// makerSoundTags: the maker's word for the factory sound of that name (only tags Live has)
func makerSoundTags(module, name string) []string {
	w := makerWordOf(module)
	if w == nil {
		return nil
	}
	var out []string
	for _, t := range w.Sounds[name] {
		if t = liveTag(t); soundVocabulary[t] {
			out = append(out, t)
		}
	}
	return out
}

// instrumentOwnTags: the instrument's tags, from the list or, where that does not name it, from its own module.json
func instrumentOwnTags(module string) []string {
	if t, ok := abletonTagsTable.Modules[module]; ok {
		return t
	}
	if w := makerWordOf(module); w != nil {
		var out []string
		for _, t := range w.Ableton {
			if soundVocabulary[t] {
				out = append(out, t)
			}
		}
		return out
	}
	return nil
}
