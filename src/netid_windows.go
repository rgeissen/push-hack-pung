//go:build windows

package main

import (
	"fmt"
	"strconv"
	"syscall"
	"unsafe"
)

// netid_windows.go: which network is home (netid.go), on Windows: the default
// route from the IPv4 forwarding table, and the router's hardware address by
// an ARP request (which also keeps the router in the table: netid.go nudges it).

var (
	iphlp              = syscall.NewLazyDLL("iphlpapi.dll")
	pGetIpForwardTable = iphlp.NewProc("GetIpForwardTable")
	pSendARP           = iphlp.NewProc("SendARP")
)

// MIB_IPFORWARDROW
type ipForwardRow struct {
	Dest, Mask, Policy, NextHop, IfIndex uint32
	Type, Proto, Age, NextHopAS, Metric1 uint32
	Metric2, Metric3, Metric4, Metric5   uint32
}

func ipv4(a uint32) string {
	return fmt.Sprintf("%d.%d.%d.%d", a&0xff, a>>8&0xff, a>>16&0xff, a>>24&0xff)
}

// defaultRoute: the router this PC's traffic leaves by, and the interface's index
func defaultRoute() (gateway, iface string) {
	var size uint32
	pGetIpForwardTable.Call(0, uintptr(unsafe.Pointer(&size)), 1)
	if size == 0 {
		return "", ""
	}
	buf := make([]byte, size)
	if r, _, _ := pGetIpForwardTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 1); r != 0 {
		return "", ""
	}
	n := *(*uint32)(unsafe.Pointer(&buf[0]))
	rowSize := unsafe.Sizeof(ipForwardRow{})
	best := uint32(1<<32 - 1)
	for i := uint32(0); i < n; i++ {
		off := 4 + uintptr(i)*rowSize
		if off+rowSize > uintptr(len(buf)) {
			break
		}
		row := (*ipForwardRow)(unsafe.Pointer(&buf[off]))
		// (sorted by destination: 0.0.0.0/0 first; the lowest metric among them is Windows' own choice)
		if row.Dest == 0 && row.Mask == 0 && row.NextHop != 0 && row.Metric1 < best {
			best = row.Metric1
			gateway, iface = ipv4(row.NextHop), strconv.FormatUint(uint64(row.IfIndex), 10)
		}
	}
	return gateway, iface
}

// hardwareOf: the hardware address of a machine on this network
func hardwareOf(ip, iface string) string {
	var a [4]byte
	if _, err := fmt.Sscanf(ip, "%d.%d.%d.%d", &a[0], &a[1], &a[2], &a[3]); err != nil {
		return ""
	}
	dst := uint32(a[0]) | uint32(a[1])<<8 | uint32(a[2])<<16 | uint32(a[3])<<24
	var mac [8]byte
	n := uint32(len(mac))
	if r, _, _ := pSendARP.Call(uintptr(dst), 0, uintptr(unsafe.Pointer(&mac[0])), uintptr(unsafe.Pointer(&n))); r != 0 || n < 6 {
		return ""
	}
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x", mac[0], mac[1], mac[2], mac[3], mac[4], mac[5])
}
