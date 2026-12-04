//go:build !darwin && !windows

package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// defaultRoute: the router this machine's traffic leaves by, and through which interface (/proc/net/route)
func defaultRoute() (gateway, iface string) {
	raw, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return "", ""
	}
	for _, l := range strings.Split(string(raw), "\n")[1:] {
		f := strings.Fields(l)
		if len(f) < 4 || f[1] != "00000000" {
			continue
		}
		g, err := strconv.ParseUint(f[2], 16, 32)
		if err != nil || g == 0 {
			continue
		}
		// (the address is written as the machine holds it: the first part last)
		return fmt.Sprintf("%d.%d.%d.%d", g&0xff, g>>8&0xff, g>>16&0xff, g>>24&0xff), f[0]
	}
	return "", ""
}

// hardwareOf: the hardware address of a machine on this network (/proc/net/arp)
func hardwareOf(ip, iface string) string {
	raw, err := os.ReadFile("/proc/net/arp")
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(raw), "\n")[1:] {
		f := strings.Fields(l)
		if len(f) >= 6 && f[0] == ip && f[5] == iface {
			return f[3]
		}
	}
	return ""
}
