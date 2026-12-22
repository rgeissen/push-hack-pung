package main

// netfactory.go: a module's FACTORY presets in the network - as references,
// never as files (docs/OPEN-NETWORK.md, "Factory presets").
//
// The owner, 2026-11-30, settled this: a factory preset in the network is
// "a reference, not a file". The difference matters more than it looks.
//
// A factory preset is not the player's. It came with the module - and for
// an emulator it is the manufacturer's factory bank, which never leaves a
// player's own deployments by a rule of the first tier. So nothing of its
// CONTENT travels here: what travels is "the module `surge`, bank B,
// number 12, called Lush Pad", which anybody who has that module can select
// for themselves. It costs one short line, it is checkable, and there is
// nothing in it that is not already in everyone's copy of the module.
//
// What a deployment can name is what it has actually HEARD: Pung learns a
// factory preset's name as it is played (soundIndex.Names), so a deployment
// offers the ones it has seen and no others. That is honest, and it is also
// why this is worth having: between them, the members have heard far more
// of a module's factory presets than any one player has.
//
// Three rules hold:
//
//	off by default    a player says yes to naming their factory presets
//	                  (settings: share_factory), and the finder shows them
//	                  only when asked for (the "factory presets" switch).
//	never an emulator a module whose assets are required and name files is
//	                  not on this network in any shape, and that includes
//	                  the names of its factory bank.
//	never a file      a factory reference is never fetched and never taken
//	                  in: the one thing to do with it is select it in the
//	                  module, which is the player's own doing.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	kindFactory     = "factory"
	maxFactoryNamed = 2000 // factory presets one deployment names at once
)

// factoryID: what a factory reference is called in the network. It is not a
// checksum (there are no bytes): it is the module, the bank and the number,
// which is what the player has to select to hear it.
func factoryID(module, bank string, index int) string {
	return module + "/" + strings.ReplaceAll(bank, "/", "-") + "/" + strconv.Itoa(index)
}

// readFactoryID: the module, the bank and the number back out of one
func readFactoryID(id string) (module, bank string, index int, ok bool) {
	parts := strings.Split(id, "/")
	if len(parts) != 3 {
		return "", "", 0, false
	}
	module = cleanModuleID(parts[0])
	bank = cleanNick(parts[1])
	i, err := strconv.Atoi(parts[2])
	if module == "" || err != nil || i < 0 || i > 100000 {
		return "", "", 0, false
	}
	return module, bank, i, true
}

// factoryOffer: the factory presets this deployment can name. Read from
// what each module's index has learned, which is what was actually played.
func (n *network) factoryOffer() []netLibraryItem {
	if n == nil || n.h == nil || n.h.sounds == nil || !n.h.settings.get().ShareFactory {
		return nil
	}
	var out []netLibraryItem
	me := n.nick()
	for _, m := range n.h.sounds.Library() {
		if n.excluded(m.ID) {
			continue // an emulator: not its sounds, and not their names either
		}
		if n.unpublished(m.ID) {
			continue
		}
		ix := n.h.sounds.store.Index(m.ID)
		banks := make([]string, 0, len(ix.Names))
		for k := range ix.Names {
			banks = append(banks, k)
		}
		sort.Strings(banks)
		for _, key := range banks {
			bank := strings.TrimPrefix(key, "factory/")
			nums := make([]int, 0, len(ix.Names[key]))
			for s := range ix.Names[key] {
				if i, err := strconv.Atoi(s); err == nil {
					nums = append(nums, i)
				}
			}
			sort.Ints(nums)
			for _, i := range nums {
				name := ix.Names[key][strconv.Itoa(i)]
				if name == "" || isSentinelName(name) {
					continue
				}
				if len(out) >= maxFactoryNamed {
					return out
				}
				out = append(out, netLibraryItem{
					ID: factoryID(m.ID, bank, i), Kind: kindFactory, Name: cleanNick(name),
					Module: m.ID, By: me, Size: 0,
				})
			}
		}
	}
	return out
}

// factoryFind: this deployment's factory references, as a query sees them
func (n *network) factoryFind(q netQuery) ([]netLibraryItem, bool) {
	if q.Kind != "" && q.Kind != kindFactory {
		return nil, false
	}
	words := strings.Fields(q.Q)
	var out []netLibraryItem
	for _, it := range n.factoryOffer() {
		if q.Module != "" && it.Module != q.Module {
			continue
		}
		if q.Tag != "" {
			continue // a factory reference carries no tag of its own yet
		}
		if len(words) > 0 && !wordsMatch(it, words) {
			continue
		}
		out = append(out, it)
	}
	more := len(out) > q.Limit
	if more && q.Limit > 0 {
		out = out[:q.Limit]
	}
	return out, more
}

// factoryClean: a factory reference as a stranger sent it
func factoryClean(it netLibraryItem) (netLibraryItem, error) {
	module, bank, index, ok := readFactoryID(it.ID)
	if !ok {
		return it, fmt.Errorf("that is not a factory preset")
	}
	name := cleanNick(it.Name)
	if name == "" {
		name = fmt.Sprintf("%s %d", module, index+1)
	}
	return netLibraryItem{ID: factoryID(module, bank, index), Kind: kindFactory, Name: name,
		Module: module, By: cleanNick(it.By), Made: time.Time{}}, nil
}

// factoryWhere: where a factory preset is, said the way a player would
// select it ("Surge, bank B, no. 12")
func factoryWhere(id string) string {
	module, bank, index, ok := readFactoryID(id)
	if !ok {
		return ""
	}
	if bank == "" {
		return fmt.Sprintf("%s, no. %d", module, index+1)
	}
	return fmt.Sprintf("%s, %s, no. %d", module, bank, index+1)
}
