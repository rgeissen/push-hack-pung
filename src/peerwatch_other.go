//go:build !linux

package main

import "context"

// watchFolders: a Mac looks at its folders every minute, and a save through
// Pung's page wakes it at once (peerwatch_linux.go watches them on Linux)
func (s *syncer) watchFolders(ctx context.Context) {}
