package main

import (
	"path/filepath"
	"strings"
)

// userDirsValue: a folder from the text of xdg-user-dirs' file (`XDG_MUSIC_DIR="$HOME/Music"`): only "$HOME/…"
// and absolute paths, as the format allows; the root and home itself are no answer (place_desktop.go)
func userDirsValue(text, key, home string) (string, bool) {
	for _, l := range strings.Split(text, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), "=")
		if !ok || strings.TrimSpace(k) != key {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		switch {
		case v == "$HOME" || v == "$HOME/":
			return "", false
		case strings.HasPrefix(v, "$HOME/"):
			v = filepath.Join(home, v[len("$HOME/"):])
		case !filepath.IsAbs(v):
			return "", false
		}
		if v = filepath.Clean(v); v == "/" || v == filepath.Clean(home) {
			return "", false
		}
		return v, true
	}
	return "", false
}
