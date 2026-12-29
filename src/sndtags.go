package main

// sndtags.go: what a sound is, in Live's own words - worked out once, where
// a sound enters the network, so that a million sounds can be found by
// something other than their names (docs/OPEN-NETWORK.md, "Tags").
//
// The shape is abletonSync's (the owner's other project, which tags an
// Ableton library), and so are its rules, which were learned the hard way
// there:
//
//	one vocabulary       a tag is Live's own (ableton-tags.json's
//	                     "vocabulary", read from what Live 12/13 ships on a
//	                     Push 3) or it is not a tag. So a tag means the same
//	                     in Pung, in Live's browser and on the Push, and a
//	                     stranger cannot invent one.
//	best evidence first  the maker's own word, then the sound's name, then
//	                     the instrument. Each rule is only let near a group
//	                     no better rule has spoken for.
//	a wrong tag is worse than none
//	                     a name that says nothing gets nothing. Nothing is
//	                     guessed to fill a row.
//	every tag says why   a derived tag carries its rule and its evidence and
//	                     is shown as worked out, never as the player's word.
//	a tag belongs to the sound, not to a copy
//	                     here that is the sound's SHA-256, which is what the
//	                     network calls things anyway.
//
// Two of abletonSync's rules are deliberately NOT here. Its AI step (a
// model reads a vendor's folder names, cached once) has no place between
// strangers: a tag that cost an API call on somebody else's sound is a tag
// nobody can check, and a deployment does not send a maker's sound names to
// a third party on its own. And its folder rule (a tag that four fifths of
// a folder's tagged sounds share is the folder's) does not carry over: in
// an Ableton library a folder is the vendor's classification of what is in
// it, while here a sound's folder is the INSTRUMENT, and an instrument is
// not a classification of its sounds - that rule would tag every sound of
// one synth alike.
//
// What is not done yet, and would be the strongest rule of all: a sound's
// own shape. Pung, unlike a program that only sees files, has the engine -
// a sound is a state for a module whose parameters it knows - so the
// attack, the release, the cutoff, the glide and the voice count could
// decide pad against lead against keys. abletonSync does that, but only
// where it MEASURED that it works (per instrument and per pair of tags,
// against Ableton's own tagged presets: recall at least 0.6, wrong at most
// 0.15 of the time, else the ambiguity stands). There is no tagged corpus
// of Pung sounds to measure against, so the rule is left out rather than
// claimed. tagsFromShape is where it goes.

import (
	"sort"
	"strings"
)

// soundTag: one tag, and why this sound has it
type soundTag struct {
	Tag  string `json:"tag"`
	Why  string `json:"why,omitempty"`  // the evidence, in words a player can check
	Rule string `json:"rule,omitempty"` // maker | name | instrument
}

const (
	tagByMaker      = "maker"      // the player whose sound it is said so
	tagByName       = "name"       // its name says so
	tagByInstrument = "instrument" // the instrument it is for is tagged so
	maxSoundTags    = 8
)

// soundVocabulary: the tags that exist, and nothing else ever is one
var soundVocabulary = func() map[string]bool {
	out := map[string]bool{}
	for _, t := range abletonTagsTable.Vocabulary {
		out[t] = true
	}
	return out
}()

// tagGroup: the part of a tag that says which question it answers
// ("Sounds|Bass|Synth Bass" -> "Sounds"). A rule never speaks for a group a
// better rule has spoken for.
func tagGroup(t string) string {
	if i := strings.IndexByte(t, '|'); i > 0 {
		return t[:i]
	}
	return t
}

// tagFamily: how specific two tags are of the same thing ("Sounds|Bass" and
// "Sounds|Bass|Synth Bass" are one family; the more specific one wins)
func tagFamily(t string) string {
	parts := strings.Split(t, "|")
	if len(parts) >= 2 {
		return parts[0] + "|" + parts[1]
	}
	return t
}

// soundGroups: the groups that describe a SOUND. "Devices|..." describes the
// instrument, not what it is playing, so it is never a sound's tag.
var soundGroups = map[string]bool{"Sounds": true, "Character": true, "Type": true}

// what a word in a sound's name says. Only words that state what the sound
// is: never a mood, a style, a product or a person ("Acid Meltdown" says
// nothing, and nothing is what it gets).
var soundWords = map[string]string{
	// the nine sound classes Live offers
	"bass": "Sounds|Bass", "basses": "Sounds|Bass", "bassline": "Sounds|Bass",
	"808": "Sounds|Bass", "sub": "Sounds|Bass",
	"lead": "Sounds|Lead", "leads": "Sounds|Lead",
	"pad": "Sounds|Pad", "pads": "Sounds|Pad", "drone": "Sounds|Pad",
	"key": "Sounds|Piano & Keys", "keys": "Sounds|Piano & Keys", "piano": "Sounds|Piano & Keys",
	"keyboard": "Sounds|Piano & Keys", "clav": "Sounds|Piano & Keys", "clavinet": "Sounds|Piano & Keys",
	"harpsichord": "Sounds|Piano & Keys", "organ": "Sounds|Piano & Keys",
	"rhodes": "Sounds|Piano & Keys|Electric Piano", "wurli": "Sounds|Piano & Keys|Electric Piano",
	"wurlitzer": "Sounds|Piano & Keys|Electric Piano", "epiano": "Sounds|Piano & Keys|Electric Piano",
	"voice": "Sounds|Voice", "vocal": "Sounds|Voice", "vocals": "Sounds|Voice", "vox": "Sounds|Voice",
	"choir": "Sounds|Voice", "formant": "Sounds|Voice", "vowel": "Sounds|Voice",
	// what it is like
	"acoustic": "Character|Acoustic", "analog": "Character|Analog", "analogue": "Character|Analog",
	"arp": "Character|Arpeggiated", "arpeggio": "Character|Arpeggiated", "arpeggiated": "Character|Arpeggiated",
	"bright": "Character|Bright", "chopped": "Character|Chopped", "chop": "Character|Chopped",
	"chord": "Character|Chord", "chords": "Character|Chord",
	"cinematic": "Character|Cinematic", "clean": "Character|Clean", "dark": "Character|Dark",
	"digital": "Character|Digital", "distorted": "Character|Distorted", "dist": "Character|Distorted",
	"evolving": "Character|Evolving", "inharmonic": "Character|Inharmonic",
	"lofi": "Character|Lofi & Vinyl", "vinyl": "Character|Lofi & Vinyl",
	"modulated": "Character|Modulated", "perc": "Character|Percussive", "percussive": "Character|Percussive",
	"punchy": "Character|Punchy", "rhythmic": "Character|Rhythmic", "snappy": "Character|Snappy",
	"soft": "Character|Soft", "spacious": "Character|Spacious", "stab": "Character|Stab", "stabs": "Character|Stab",
	"synthetic": "Character|Synthetic", "textural": "Character|Textural", "texture": "Character|Textural",
}

// two words that say more than either alone, read before single words
var soundPhrases = [][2]string{
	{"synth bass", "Sounds|Bass|Synth Bass"},
	{"synth keys", "Sounds|Piano & Keys|Synth Keys"},
	{"synth voice", "Sounds|Voice|Synth Voice"},
	{"electric piano", "Sounds|Piano & Keys|Electric Piano"},
	{"lo-fi", "Character|Lofi & Vinyl"},
	{"lo fi", "Character|Lofi & Vinyl"},
}

// soundTagWords: a name, in words, lower case
func soundTagWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '#' || r == '-' && false)
	})
}

// deriveSoundTags: what this sound is, best evidence first. mine are the
// tags its player gave it (or that came with it from its maker), which are
// never worked out again and never argued with.
func deriveSoundTags(name, module string, mine []string) []soundTag {
	var out []soundTag
	spoken := map[string]string{}   // group -> the rule that spoke for it
	families := map[string]string{} // family -> the tag held, so the specific one wins

	add := func(tag, why, rule string) {
		if !soundVocabulary[tag] || !soundGroups[tagGroup(tag)] {
			return // not a tag at all, or one that describes the instrument
		}
		g, f := tagGroup(tag), tagFamily(tag)
		if was, ok := spoken[g]; ok && was != rule {
			return // a better rule has answered this question already
		}
		if held, ok := families[f]; ok {
			if strings.Count(held, "|") >= strings.Count(tag, "|") {
				return // what is held is at least as specific
			}
			for i := range out {
				if out[i].Tag == held {
					out = append(out[:i], out[i+1:]...)
					break
				}
			}
		}
		families[f] = tag
		spoken[g] = rule
		out = append(out, soundTag{Tag: tag, Why: why, Rule: rule})
	}

	// 1. the maker's own word
	for _, t := range mine {
		add(t, "its maker tagged it so", tagByMaker)
	}
	// 2. its name. Two words first ("Synth Bass"), then single words; where
	// the name names several sound classes, the LAST one is what it is
	// ("String Bass" is a bass, "Bass Strings" strings), as abletonSync
	// reads a preset's name.
	low := " " + strings.ToLower(name) + " "
	// "E Piano", "E-Piano": whole words only ("The Piano" is no electric one)
	for _, p := range []string{" e piano ", " e-piano ", " e.piano ", " e. piano "} {
		if strings.Contains(low, p) {
			add("Sounds|Piano & Keys|Electric Piano", "its name says \""+strings.TrimSpace(p)+"\"", tagByName)
		}
	}
	for _, p := range soundPhrases {
		if strings.Contains(low, " "+p[0]+" ") || strings.Contains(low, p[0]) {
			add(p[1], "its name says \""+p[0]+"\"", tagByName)
		}
	}
	words := soundTagWords(name)
	var head string
	var headWord string
	for _, w := range words {
		t := soundWords[w]
		if t == "" {
			continue
		}
		if tagGroup(t) == "Sounds" {
			head, headWord = t, w // the last one wins
			continue
		}
		add(t, "its name says \""+w+"\"", tagByName)
	}
	if head != "" {
		add(head, "its name says \""+headWord+"\"", tagByName)
	}
	// 3. the instrument it is for: where its own tags name what kind of
	// sound it makes (a 303 is a synth bass, Quark a pad), and only where
	// the name has not said.
	if module != "" {
		for _, t := range instrumentOwnTags(module) {
			if soundGroups[tagGroup(t)] {
				add(t, module+" is tagged so in Live", tagByInstrument)
			}
		}
	}
	// 4. its shape, which is not read yet (see the head of this file)
	out = append(out, tagsFromShape(module, name)...)
	// 5. nothing has spoken: it is at least a sound of its instrument, and carries the instrument's own tags (no sound
	// without a tag: soundmaker.go). The maker's word given in `mine` counts as having spoken.
	if len(out) == 0 && len(mine) == 0 && module != "" {
		for _, t := range instrumentOwnTags(module) {
			if soundVocabulary[t] {
				out = append(out, soundTag{Tag: t, Why: "a sound of " + module, Rule: tagByInstrument})
			}
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Tag < out[j].Tag })
	if len(out) > maxSoundTags {
		out = out[:maxSoundTags]
	}
	return out
}

// tagsFromShape: what the sound itself says - the envelope, the filter, the
// glide, the voices. Not read: it is only worth reading where it has been
// measured to decide better than nothing, and there is no tagged corpus of
// Pung sounds to measure against yet (see the head of this file). This is
// where that rule goes, so that it is one function and one measurement, not
// a guess sprinkled through the derivation.
func tagsFromShape(module, name string) []soundTag { return nil }

// tagList: the tags alone, for what travels and what is filtered on
func tagList(tags []soundTag) []string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		out = append(out, t.Tag)
	}
	return out
}

// cleanTags: tags as a stranger sent them - Live's own or nothing, and
// never more than a handful
func cleanTags(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.TrimSpace(t)
		if !soundVocabulary[t] || !soundGroups[tagGroup(t)] || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
		if len(out) >= maxSoundTags {
			break
		}
	}
	sort.Strings(out)
	return out
}

// tagsAgreed: the tags of a thing as this deployment has them - what its
// maker said, what was worked out here, and what the members agree on, kept
// apart so that the page can say which is which.
type tagsAgreed struct {
	Maker   []string `json:"maker,omitempty"`
	Here    []string `json:"here,omitempty"`
	Network []string `json:"network,omitempty"`
}

func (t tagsAgreed) all() []string {
	seen := map[string]bool{}
	var out []string
	for _, list := range [][]string{t.Maker, t.Here, t.Network} {
		for _, s := range list {
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	sort.Strings(out)
	return out
}
