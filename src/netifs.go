package main

// netifs.go: the networks this machine is on, asked in one place. Android answers no app that asks for its interfaces
// (since Android 11 a netlink question is refused), so the app says them there instead: netifs_apk.go.

import "net"

// machineNets: every address of this machine with its range, of the interfaces that are up and lead somewhere
var machineNets = func() []*net.IPNet {
	var out []*net.IPNet
	ifs, _ := net.Interfaces()
	for _, i := range ifs {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok {
				out = append(out, n)
			}
		}
	}
	return out
}
