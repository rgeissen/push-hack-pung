//go:build apk

package main

import (
	"testing"
)

// The app's words reach Go, and the deployment goes by the name its owner gave the device (Android's own is "localhost")
func TestTheAppsWordsReachPung(t *testing.T) {
	was := hostName
	defer func() { hostName = was }()
	t.Setenv("PUNG_DEVICE_NAME", "Anna's tablet")
	takeAppEnv()
	if n, _ := hostName(); n != "Anna's tablet" {
		t.Fatalf("the device is called %q", n)
	}
	if n, _ := (localReader{}).hostname(), 0; n != "Anna's tablet" {
		t.Fatalf("a report calls it %q", n)
	}
}
