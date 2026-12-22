package main

import "os"

// hostName: what this deployment's machine calls itself: a stack made here says it, and a peer is told it. An Android
// device's own answer is "localhost" (place_apk.go puts the name its owner gave it here).
var hostName = os.Hostname
