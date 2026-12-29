package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// screenList reads one of the lists the screens are drawn from without a deployment (scripts/screens/<name>: an
// object by instrument), with the same list of a private checkout of instruments beside it where there is one
// (instruments/scripts/screens/<name>, scripts/instruments.py). Core alone has the first only.
func screenList(name string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join("..", "scripts", "screens", name))
	if err != nil {
		return nil, err
	}
	more, err := os.ReadFile(filepath.Join("..", "instruments", "scripts", "screens", name))
	if err != nil {
		return raw, nil
	}
	var a, b map[string]json.RawMessage
	if json.Unmarshal(raw, &a) != nil || json.Unmarshal(more, &b) != nil {
		return raw, nil
	}
	for k, v := range b {
		a[k] = v
	}
	return json.Marshal(a)
}
