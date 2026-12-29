package main

// sounds_yours.go: what the player brought in is the player's (the owner, 2026-12-28: "All imported presets should be
// inside folders of the user, not in factory").
//
// An instrument lists the player's own files as banks beside its own: a DX7 cartridge, a .vital bank, a folder of Diva
// presets. On the instrument they are banks like any other, chosen and loaded as those are, and a sound of one is still
// a sound of a bank (soundRef "factory"). In a browser they stand under User, below the presets the player saved: what
// is under Factory is what comes with the instrument, and nothing else: made for it, or free to be passed on with it.
//
// Which is which is known where the instrument names its own banks (own-banks.json, or "own_banks" in its module.json).
// Where nobody can say, a bank stays under Factory.

import "slices"

// markYours: which of the banks are the player's
func (lib *soundLib) markYours(module string, pl presetList, banks []bankRow) {
	if lib.h == nil || !pl.chooser() || len(banks) == 0 {
		return
	}
	specs := lib.h.playerSpecs(module)
	if !takesFiles(specs) {
		return
	}
	dir := lib.h.moduleDir(module)
	if len(ownBanks[module]) == 0 && len(ownBanksIn(dir)) == 0 {
		return
	}
	for i := range banks {
		banks[i].Yours = !ownBank(dir, specs, module, banks[i].Name)
	}
}

// yourBank: the bank of that name in d's list is the player's
func (lib *soundLib) yourBank(d *device, bank string) bool {
	fv, pl, ok := lib.factoryNow(d)
	if !ok || fv == nil {
		return false
	}
	lib.markYours(d.c.module, pl, fv.Banks)
	return slices.ContainsFunc(fv.Banks, func(b bankRow) bool { return b.Yours && b.Name == bank })
}

// ownRows: the banks that are the instrument's own
func ownRows(banks []bankRow) []bankRow {
	if !slices.ContainsFunc(banks, func(b bankRow) bool { return b.Yours }) {
		return banks
	}
	out := []bankRow{}
	for _, b := range banks {
		if !b.Yours {
			out = append(out, b)
		}
	}
	return out
}

// totalOf: how many sounds the instrument's own banks hold, or the player's (-1: not every one is known yet)
func totalOf(f *factoryView, yours bool) int {
	if f == nil {
		return 0
	}
	if !slices.ContainsFunc(f.Banks, func(b bankRow) bool { return b.Yours }) {
		if yours {
			return 0
		}
		return f.total()
	}
	sum := 0
	for _, b := range f.Banks {
		if b.Yours != yours {
			continue
		}
		if b.Count < 0 {
			return -1
		}
		sum += b.Count
	}
	return sum
}

// yourRows: the player's folders, as the bank column under User has them
func (sb *sbState) yourRows() []bankRow {
	if sb.m == nil || sb.m.v.Factory == nil {
		return nil
	}
	var out []bankRow
	for _, b := range sb.m.v.Factory.Banks {
		if b.Yours {
			out = append(out, b)
		}
	}
	return out
}

// yourFolder: the folder of the player's User is open on (in: it is on one), its list as Pung knows it (nil: not yet)
func (sb *sbState) yourFolder() (f *factoryView, in bool) {
	if sb.m == nil || sb.source != srcUser {
		return nil, false
	}
	rows := sb.bankRows()
	if sb.ubank < 0 || sb.ubank >= len(rows) || !rows[sb.ubank].Yours {
		return nil, false
	}
	return sb.m.v.Factory.at(rows[sb.ubank].Name), true
}

// inYours: the device's sound is of a folder of the player's: the row of it under User, and the sound's place in it
// (-1: it is not). Asked before showOwn has gone to a bank of the instrument's: by where the sound is (home).
func (sb *sbState) inYours(f *factoryView) (bank, sound int) {
	if f == nil || f.home == "" || f.homeAt < 0 {
		return -1, 0
	}
	keep := sb.source
	defer func() { sb.source = keep }()
	sb.source = srcUser
	for i, b := range sb.bankRows() {
		if b.Yours && b.Name == f.home {
			return i, f.homeAt
		}
	}
	return -1, 0
}

// showOwn: Factory is open on a bank of the instrument's own, whatever bank the device stands in. Caller holds u.mu.
func (sb *sbState) showOwn(m *sbModel) {
	f := m.v.Factory
	if f == nil || !slices.ContainsFunc(f.Banks, func(b bankRow) bool { return b.Yours && b.Name == f.Bank }) {
		return
	}
	own := ownRows(f.Banks)
	if len(own) == 0 { // (nothing but the player's: Factory is empty)
		o := *f
		o.Bank, o.BankAt, o.Count, o.Index, o.Names = "", -1, 0, -1, nil
		m.v.Factory, sb.fbank = &o, ""
		return
	}
	o := f.at(own[0].Name)
	if o == nil { // (not read yet)
		c := *f
		c.Bank, c.BankAt, c.Count, c.Index, c.Names = own[0].Name, own[0].Index, 0, -1, nil
		o = &c
	}
	m.v.Factory, sb.fbank = o, own[0].Name
}

// keepUserBank: the row User is open on is the same bank when banks came or went (a first preset saved: UNFILED). Caller
// holds u.mu; m is about to take the place of sb.m.
func (sb *sbState) keepUserBank(m *sbModel) {
	if sb.m == nil || sb.ubank <= ubankAll {
		return
	}
	was, source := sb.m, sb.source
	defer func() { sb.m, sb.source = was, source }()
	sb.source = srcUser
	rows := sb.bankRows()
	if sb.ubank >= len(rows) {
		return
	}
	of := rows[sb.ubank]
	sb.m = m
	for i, b := range sb.bankRows() {
		if i > ubankAll && b.Name == of.Name && b.Yours == of.Yours {
			sb.ubank = i
			return
		}
	}
	sb.ubank = ubankAll
}

// apart: the instrument's own sounds, and the player's of its list
func (sb *sbState) apart(rows []sbRow) (own, yours []sbRow) {
	is := map[string]bool{}
	for _, b := range sb.yourRows() {
		is[b.Name] = true
	}
	for _, r := range rows {
		if r.yours = is[r.ref.Bank]; r.yours {
			yours = append(yours, r)
		} else {
			own = append(own, r)
		}
	}
	return own, yours
}
