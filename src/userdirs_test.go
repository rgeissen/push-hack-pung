package main

import "testing"

// A Linux computer's Music folder is where xdg-user-dirs names it, in the player's language, and only a real folder
// counts: never the root or home itself, never a path relative to nothing (place_desktop.go).
func TestUserDirsNameThePlayersFolders(t *testing.T) {
	text := "# written by xdg-user-dirs-update\nXDG_DESKTOP_DIR=\"$HOME/Schreibtisch\"\nXDG_MUSIC_DIR=\"$HOME/Musik\"\n" +
		"XDG_VIDEOS_DIR=\"$HOME/\"\nXDG_PICTURES_DIR=\"/srv/pics\"\nXDG_TEMPLATES_DIR=\"Vorlagen\"\nXDG_PUBLICSHARE_DIR=\"/\"\n"
	for _, c := range []struct {
		key, want string
		ok        bool
	}{
		{"XDG_MUSIC_DIR", "/home/p/Musik", true},
		{"XDG_DESKTOP_DIR", "/home/p/Schreibtisch", true},
		{"XDG_PICTURES_DIR", "/srv/pics", true},
		{"XDG_VIDEOS_DIR", "", false},      // (home itself)
		{"XDG_TEMPLATES_DIR", "", false},   // (relative)
		{"XDG_PUBLICSHARE_DIR", "", false}, // (the root)
		{"XDG_DOWNLOAD_DIR", "", false},    // (not named)
	} {
		got, ok := userDirsValue(text, c.key, "/home/p")
		if got != c.want || ok != c.ok {
			t.Errorf("%s: %q %v, want %q %v", c.key, got, ok, c.want, c.ok)
		}
	}
}
