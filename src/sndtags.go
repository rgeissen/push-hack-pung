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
// A sound's own shape - its attack, its release, what it is made of - is read by the instrument, which knows its own
// numbers, and answered to Pung as suggestions beside what the maker said (soundmaker.go, "sound_suggests"). Pung itself
// reads none: abletonSync does that only where it MEASURED that it works, and so must an instrument that answers it.

import (
	"slices"
	"sort"
	"strings"
)

// soundTag: one tag, and why this sound has it
type soundTag struct {
	Tag  string `json:"tag"`
	Why  string `json:"why,omitempty"`  // the evidence, in words a player can check
	Rule string `json:"rule,omitempty"` // maker | sound | name | instrument
}

const (
	tagByMaker      = "maker"      // the player whose sound it is said so
	tagBySound      = "sound"      // its instrument worked it out from the sound and what is written on its file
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

// tagQuestion: which question a tag answers. What a sound is, Live says in two groups: a snare is no kind of "Sounds",
// it is "Drums|Snare".
func tagQuestion(t string) string {
	if g := tagGroup(t); g != "Drums" {
		return g
	}
	return "Sounds"
}

// saysKind: the tag says what kind of sound it is (not what it is like)
func saysKind(t string) bool { return tagQuestion(t) == "Sounds" }

// liveTag: a tag as Live writes it: its other spelling of the same word is read as the one it uses most
func liveTag(t string) string {
	if to, ok := abletonTagsTable.Spellings[t]; ok {
		return to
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
var soundGroups = map[string]bool{"Sounds": true, "Drums": true, "Character": true, "Type": true}

// what a word in a sound's name says. Only words that state what the sound
// is: never a mood, a style, a product or a person ("Acid Meltdown" says
// nothing, and nothing is what it gets).
var soundWords = map[string]string{
	// what it is: Live's kinds of sound, the finer word where the name has it. Which kind a word is, is how Live tags its
	// own library: a harpsichord is Piano & Keys, a celesta Mallets, a drone Atmosphere
	"bass": "Sounds|Bass", "basses": "Sounds|Bass", "bassline": "Sounds|Bass", "sub": "Sounds|Bass",
	"808":   "Sounds|Bass|808 Bass",
	"reese": "Sounds|Bass|Synth Bass",
	"lead":  "Sounds|Lead", "leads": "Sounds|Lead",
	"pad": "Sounds|Pad", "pads": "Sounds|Pad",
	"key": "Sounds|Piano & Keys", "keys": "Sounds|Piano & Keys", "keyboard": "Sounds|Piano & Keys", "keyboards": "Sounds|Piano & Keys",
	"piano": "Sounds|Piano & Keys|Piano", "pianos": "Sounds|Piano & Keys|Piano", "pianoforte": "Sounds|Piano & Keys|Piano",
	"organ": "Sounds|Piano & Keys|Organ", "organs": "Sounds|Piano & Keys|Organ", "hammond": "Sounds|Piano & Keys|Organ", "harmonium": "Sounds|Piano & Keys|Organ",
	"clav": "Sounds|Piano & Keys|Clav", "clavi": "Sounds|Piano & Keys|Clav", "clavinet": "Sounds|Piano & Keys|Clav",
	"harpsichord": "Sounds|Piano & Keys", "accordion": "Sounds|Piano & Keys", "celesta": "Sounds|Mallets", "celeste": "Sounds|Mallets",
	"rhodes": "Sounds|Piano & Keys|Electric Piano", "wurli": "Sounds|Piano & Keys|Electric Piano", "wurlitzer": "Sounds|Piano & Keys|Electric Piano", "epiano": "Sounds|Piano & Keys|Electric Piano",
	"voice": "Sounds|Voice", "voices": "Sounds|Voice", "vocal": "Sounds|Voice", "vocals": "Sounds|Voice", "vox": "Sounds|Voice", "formant": "Sounds|Voice", "vowel": "Sounds|Voice",
	"choir": "Sounds|Voice|Choir", "choirs": "Sounds|Voice|Choir", "chorale": "Sounds|Voice|Choir",
	"strings": "Sounds|Strings", "string": "Sounds|Strings",
	"violin": "Sounds|Strings|Violin", "violins": "Sounds|Strings|Violin",
	"viola": "Sounds|Strings|Viola", "violas": "Sounds|Strings|Viola",
	"cello": "Sounds|Strings|Cello", "cellos": "Sounds|Strings|Cello", "celli": "Sounds|Strings|Cello",
	"contrabass": "Sounds|Strings|Double Bass",
	"brass":      "Sounds|Brass", "horn": "Sounds|Brass", "horns": "Sounds|Brass",
	"trumpet": "Sounds|Brass|Trumpet", "trumpets": "Sounds|Brass|Trumpet",
	"trombone": "Sounds|Brass|Trombone", "trombones": "Sounds|Brass|Trombone",
	"tuba":     "Sounds|Brass|Tuba",
	"woodwind": "Sounds|Woodwind", "woodwinds": "Sounds|Woodwind",
	"flute": "Sounds|Woodwind|Flute", "flutes": "Sounds|Woodwind|Flute", "piccolo": "Sounds|Woodwind|Flute",
	"oboe":     "Sounds|Woodwind|Oboe",
	"clarinet": "Sounds|Woodwind|Clarinet",
	"bassoon":  "Sounds|Woodwind|Bassoon",
	"sax":      "Sounds|Woodwind|Sax", "saxophone": "Sounds|Woodwind|Sax",
	"guitar": "Sounds|Guitar & Plucked", "guitars": "Sounds|Guitar & Plucked", "pluck": "Sounds|Guitar & Plucked", "plucks": "Sounds|Guitar & Plucked", "plucked": "Sounds|Guitar & Plucked",
	"harp": "Sounds|Guitar & Plucked|Harp", "harps": "Sounds|Guitar & Plucked|Harp",
	"sitar": "Sounds|Guitar & Plucked|Sitar",
	"koto":  "Sounds|Guitar & Plucked|Misc Plucked", "banjo": "Sounds|Guitar & Plucked|Misc Plucked", "mandolin": "Sounds|Guitar & Plucked|Misc Plucked", "lute": "Sounds|Guitar & Plucked|Misc Plucked", "ukulele": "Sounds|Guitar & Plucked|Misc Plucked", "zither": "Sounds|Guitar & Plucked|Misc Plucked", "dulcimer": "Sounds|Guitar & Plucked|Misc Plucked", "shamisen": "Sounds|Guitar & Plucked|Misc Plucked",
	"mallet": "Sounds|Mallets", "mallets": "Sounds|Mallets",
	"bell": "Sounds|Mallets|Bell Chromatic", "bells": "Sounds|Mallets|Bell Chromatic",
	"glockenspiel": "Sounds|Mallets|Glockenspiel", "glock": "Sounds|Mallets|Glockenspiel",
	"marimba":    "Sounds|Mallets|Marimba",
	"vibraphone": "Sounds|Mallets|Vibraphone", "vibes": "Sounds|Mallets|Vibraphone",
	"xylophone": "Sounds|Mallets|Xylophone",
	"kalimba":   "Sounds|Mallets|Misc Mallets", "mbira": "Sounds|Mallets|Misc Mallets",
	"atmosphere": "Sounds|Ambience & FX|Atmosphere", "atmo": "Sounds|Ambience & FX|Atmosphere", "atmos": "Sounds|Ambience & FX|Atmosphere", "drone": "Sounds|Ambience & FX|Atmosphere", "soundscape": "Sounds|Ambience & FX|Atmosphere",
	"sfx": "Sounds|Ambience & FX|Sound FX", "fx": "Sounds|Ambience & FX|Sound FX", "riser": "Sounds|Ambience & FX|Sound FX",
	"impact": "Sounds|Ambience & FX|Impact",
	"kick":   "Drums|Kick", "kicks": "Drums|Kick",
	"snare": "Drums|Snare", "snares": "Drums|Snare",
	"rimshot": "Drums|Snare|Rim",
	"clap":    "Drums|Clap", "claps": "Drums|Clap",
	"hihat": "Drums|Hihat", "hihats": "Drums|Hihat", "hat": "Drums|Hihat", "hats": "Drums|Hihat",
	"cymbal": "Drums|Cymbal", "cymbals": "Drums|Cymbal",
	"tom": "Drums|Tom", "toms": "Drums|Tom",
	"percussion": "Drums|Percussion",
	"bongo":      "Drums|Percussion|Bongo", "bongos": "Drums|Percussion|Bongo",
	"conga": "Drums|Percussion|Conga", "congas": "Drums|Percussion|Conga",
	"cowbell": "Drums|Percussion|Cowbell",
	"djembe":  "Drums|Percussion|Djembe",
	"gong":    "Drums|Percussion|Gong",
	"shaker":  "Drums|Percussion|Shaker", "maracas": "Drums|Percussion|Shaker",
	"tabla":      "Drums|Percussion|Tabla",
	"tambourine": "Drums|Percussion|Tambourine",
	"timbale":    "Drums|Percussion|Timbale", "timbales": "Drums|Percussion|Timbale",
	"timpani":   "Drums|Percussion|Timpani",
	"woodblock": "Drums|Percussion|Wood", "claves": "Drums|Percussion|Wood",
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

// two words that say more than either alone, read before single words. As the words of a name are taken apart (soundTagWords):
// "E.Piano", "E-Piano" and "E Piano" are all "e piano", and "The Piano" is none
var soundPhrases = map[string]string{
	"synth bass":       "Sounds|Bass|Synth Bass",
	"electric bass":    "Sounds|Bass|Electric Bass",
	"e bass":           "Sounds|Bass|Electric Bass",
	"fretless bass":    "Sounds|Bass|Electric Bass",
	"slap bass":        "Sounds|Bass|Electric Bass",
	"upright bass":     "Sounds|Bass|Upright Bass",
	"acoustic bass":    "Sounds|Bass|Upright Bass",
	"double bass":      "Sounds|Strings|Double Bass",
	"synth keys":       "Sounds|Piano & Keys|Synth Keys",
	"electric piano":   "Sounds|Piano & Keys|Electric Piano",
	"e piano":          "Sounds|Piano & Keys|Electric Piano",
	"synth voice":      "Sounds|Voice|Synth Voice",
	"synth choir":      "Sounds|Voice|Synth Voice",
	"synth strings":    "Sounds|Strings|Synth Strings",
	"string ensemble":  "Sounds|Strings|String Ensemble",
	"synth brass":      "Sounds|Brass|Synth Brass",
	"brass ensemble":   "Sounds|Brass|Brass Ensemble",
	"french horn":      "Sounds|Brass|French Horn",
	"french horns":     "Sounds|Brass|French Horn",
	"english horn":     "Sounds|Woodwind|English Horn",
	"electric guitar":  "Sounds|Guitar & Plucked|Electric Guitar",
	"acoustic guitar":  "Sounds|Guitar & Plucked|Acoustic Guitar",
	"classical guitar": "Sounds|Guitar & Plucked|Classical Guitar",
	"nylon guitar":     "Sounds|Guitar & Plucked|Classical Guitar",
	"synth pluck":      "Sounds|Guitar & Plucked|Synth Plucked",
	"tubular bells":    "Sounds|Mallets|Bell Chromatic",
	"music box":        "Sounds|Mallets|Misc Mallets",
	"steel drum":       "Sounds|Mallets|Misc Mallets",
	"steel drums":      "Sounds|Mallets|Misc Mallets",
	"sound fx":         "Sounds|Ambience & FX|Sound FX",
	"bass drum":        "Drums|Kick",
	"kick drum":        "Drums|Kick",
	"snare drum":       "Drums|Snare",
	"rim shot":         "Drums|Snare|Rim",
	"hi hat":           "Drums|Hihat",
	"hi hats":          "Drums|Hihat",
	"closed hihat":     "Drums|Hihat|Closed Hihat",
	"closed hat":       "Drums|Hihat|Closed Hihat",
	"open hihat":       "Drums|Hihat|Open Hihat",
	"open hat":         "Drums|Hihat|Open Hihat",
	"low tom":          "Drums|Tom|Low Tom",
	"mid tom":          "Drums|Tom|Mid Tom",
	"high tom":         "Drums|Tom|High Tom",
	"crash cymbal":     "Drums|Cymbal|Crash",
	"ride cymbal":      "Drums|Cymbal|Ride",
	"cow bell":         "Drums|Percussion|Cowbell",
	"wood block":       "Drums|Percussion|Wood",
	"lo fi":            "Character|Lofi & Vinyl",
}

// soundTagWords: a name, in words, lower case
func soundTagWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '#' || r == '-' && false)
	})
}

// deriveSoundTags: what this sound is, best evidence first. mine are the
// tags its player gave it (or that came with it from its maker), which are
// never worked out again and never argued with. worked is what the instrument
// worked out of the sound itself (soundmaker.go, suggestedTags): a suggestion,
// which knows more than the name alone.
func deriveSoundTags(name, module string, mine []string, worked ...string) []soundTag {
	var out []soundTag
	spoken := map[string]string{}   // question -> the rule that spoke for it
	families := map[string]string{} // family -> the tag held, so the specific one wins

	add := func(tag, why, rule string) {
		tag = liveTag(tag)
		if !soundVocabulary[tag] || !soundGroups[tagGroup(tag)] {
			return // not a tag at all, or one that describes the instrument
		}
		g, f := tagQuestion(tag), tagFamily(tag)
		if was, ok := spoken[g]; ok && was != rule && !(was == tagBySound && g != "Sounds") { // (what it is like: its name may add to it)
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
	// 2. what its instrument worked out of the sound
	for _, t := range worked {
		add(t, "its instrument worked it out from the sound", tagBySound)
	}
	// 3. its name. Two words that belong together first ("Synth Bass", "Bass Drum"); where
	// the name names several kinds of sound, the LAST one is what it is
	// ("Bass Lead" is a lead, "Bass Strings" strings), as abletonSync
	// reads a preset's name.
	words := soundTagWords(name)
	var head, headWord string
	for i := 0; i < len(words); i++ {
		w := words[i]
		t := ""
		if i+1 < len(words) {
			if t = soundPhrases[w+" "+words[i+1]]; t != "" {
				w += " " + words[i+1]
				i++
			}
		}
		if t == "" {
			t = soundWords[w]
		}
		if t == "" {
			continue
		}
		if saysKind(t) {
			// (a finer word is not given up for the plain one of its own kind after it: "Violin Strings")
			if !(tagFamily(head) == tagFamily(t) && strings.Count(head, "|") > strings.Count(t, "|")) {
				head, headWord = t, w
			}
			continue
		}
		add(t, "its name says \""+w+"\"", tagByName)
	}
	if head != "" {
		add(head, "its name says \""+headWord+"\"", tagByName)
	}
	// 4. the instrument it is for: where its own tags name what kind of
	// sound it makes (a 303 is a synth bass, Quark a pad), and only where
	// the name has not said.
	if module != "" {
		for _, t := range instrumentOwnTags(module) {
			if soundGroups[tagGroup(t)] {
				add(t, module+" is tagged so in Live", tagByInstrument)
			}
		}
	}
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
		t = liveTag(strings.TrimSpace(t))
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

// foreignTags: the ones in a file that are none of Live's as this Pung knows them (a later Pung's word, another
// program's): never shown, offered or counted, and left where they are when the file is written again
func foreignTags(in []string) []string {
	var out []string
	for _, t := range in {
		if u := liveTag(strings.TrimSpace(t)); soundVocabulary[u] && soundGroups[tagGroup(u)] || u == "" || len(t) > 80 || slices.Contains(out, t) {
			continue
		}
		if out = append(out, t); len(out) >= 2*maxSoundTags {
			break
		}
	}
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
