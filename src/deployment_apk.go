//go:build apk

package main

// deployment_apk.go: this Pung is the Android app's (docs/PUNG-ANDROID.md), built with `-tags apk`. A Push, a Move and a
// Linux computer are Linux too, so the build says which, as `desktop` and `move` do. It is not Go's own `android`: with the
// tag alone the same source also builds for a plain Linux on Arm, where the engine is tested without a device
// (android/standin.sh).

// #cgo CFLAGS: -DPUNG_APK=1
import "C"

const onAndroid = true

func init() { here = kindAndroid }
