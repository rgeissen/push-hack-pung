package main

// mac.go: Pung on the computer the installer runs on, where that is a Mac
// (docs/PUNG-MACOS.md, "Installing"). What is the same on every system is
// here; what asks macOS is in mac_darwin.go.

import "errors"

// macRelease: the Mac's package of a release (release.json, "macos"; macos/package.sh writes it)
type macRelease struct {
	Version     string `json:"version"`
	DownloadURL string `json:"download_url"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	MinOS       string `json:"min_os"`
}

// macInfo: this Mac, as the page shows it
type macInfo struct {
	Supported bool   `json:"supported"` // Pung can run here
	Why       string `json:"why"`       // why not
	OS        string `json:"os"`        // macOS's version
	Pung      string `json:"pung"`      // the Pung installed here ("": none)
	Running   bool   `json:"running"`   // it answers
	Port      int    `json:"port"`      // where its page is
	Live      string `json:"live"`      // a Live found on this Mac ("": none)
	LiveOpen  bool   `json:"live_open"` // Live runs now
	WebView   string `json:"webview"`   // a PC: the WebView2 runtime a device's window needs ("": none)
}

var errNotMac = errors.New("this computer is not a Mac")

// versionAtLeast: a dotted version is at least another ("14.4.1" >= "14.4")
func versionAtLeast(have, want string) bool {
	h, w := versionParts(have), versionParts(want)
	for i := 0; i < len(w); i++ {
		x := 0
		if i < len(h) {
			x = h[i]
		}
		if x != w[i] {
			return x > w[i]
		}
	}
	return true
}

func versionParts(v string) []int {
	var out []int
	n, any := 0, false
	for _, c := range v {
		if c >= '0' && c <= '9' {
			n, any = n*10+int(c-'0'), true
			continue
		}
		if c != '.' {
			break
		}
		out, n, any = append(out, n), 0, false
	}
	if any {
		out = append(out, n)
	}
	return out
}
