//go:build darwin

package main

import (
	"os/exec"
	"regexp"
	"strings"
)

var (
	reGateway = regexp.MustCompile(`(?m)^\s*gateway:\s*(\S+)`)
	reIface   = regexp.MustCompile(`(?m)^\s*interface:\s*(\S+)`)
	reArpMAC  = regexp.MustCompile(`\bat\s+([0-9a-fA-F]{1,2}(?::[0-9a-fA-F]{1,2}){5})\b`)
)

// defaultRoute: the router this Mac's traffic leaves by, and through which interface
func defaultRoute() (gateway, iface string) {
	out, err := exec.Command("/sbin/route", "-n", "get", "default").Output()
	if err != nil {
		return "", ""
	}
	if m := reGateway.FindSubmatch(out); m != nil {
		gateway = string(m[1])
	}
	if m := reIface.FindSubmatch(out); m != nil {
		iface = string(m[1])
	}
	return gateway, iface
}

// hardwareOf: the hardware address of a machine on this network
func hardwareOf(ip, iface string) string {
	out, err := exec.Command("/usr/sbin/arp", "-n", "-i", iface, ip).Output()
	if err != nil {
		return ""
	}
	if m := reArpMAC.FindSubmatch(out); m != nil {
		// (macOS writes 0:1c:… for 00:1c:…: each part to two digits)
		parts := strings.Split(string(m[1]), ":")
		for i, p := range parts {
			if len(p) == 1 {
				parts[i] = "0" + p
			}
		}
		return strings.Join(parts, ":")
	}
	return ""
}
