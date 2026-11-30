package main

// portmap_test.go: the port a deployment asks its router for (portmap.go),
// against a stand-in router that speaks NAT-PMP, and against the shapes a
// UPnP gateway answers with.

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// a router that speaks NAT-PMP (RFC 6886), as a home router does
func standInRouter(t *testing.T, refuse bool) string {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no UDP here: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 64)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			switch {
			case n >= 2 && buf[1] == 0: // the public address
				ans := make([]byte, 12)
				ans[0], ans[1] = 0, 128
				copy(ans[8:], []byte{203, 0, 113, 7}) // (a documentation address)
				conn.WriteTo(ans, from)               //nolint:errcheck
			case n >= 12 && buf[1] == 2: // a mapping for TCP
				ans := make([]byte, 16)
				ans[0], ans[1] = 0, 130
				if refuse {
					ans[2], ans[3] = 0, 2 // "not authorized", as a router with UPnP off answers
				}
				copy(ans[8:10], buf[4:6])   // the internal port
				copy(ans[10:12], buf[6:8])  // the external port it gives
				copy(ans[12:16], buf[8:12]) // the lifetime
				conn.WriteTo(ans, from)     //nolint:errcheck
			}
		}
	}()
	_, port, _ := net.SplitHostPort(conn.LocalAddr().String())
	return port
}

// pmpAt: the stand-in router answers on a port of its own, so the test
// speaks to it there (a real one is always at 5351 on the gateway).
func pmpAt(t *testing.T, port string) func() {
	t.Helper()
	was := defaultGateway
	defaultGateway = func() (string, error) { return "127.0.0.1", nil }
	wasPort := natPMPTestPort
	n, _ := strconv.Atoi(port)
	natPMPTestPort = n
	return func() { defaultGateway, natPMPTestPort = was, wasPort }
}

func TestTheRouterGivesAPort(t *testing.T) {
	port := standInRouter(t, false)
	defer pmpAt(t, port)()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m, err := pmpMap(ctx, 7722)
	if err != nil {
		t.Fatalf("the router gave nothing: %v", err)
	}
	if m.External != "203.0.113.7:7722" || m.How != "nat-pmp" {
		t.Fatalf("it gave %+v", m)
	}
	if time.Until(m.Until) < time.Hour {
		t.Fatalf("the lifetime came back as %v", time.Until(m.Until))
	}
}

func TestARouterThatSaysNoIsNotAFailureOfPungs(t *testing.T) {
	port := standInRouter(t, true)
	defer pmpAt(t, port)()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := pmpMap(ctx, 7722); err == nil {
		t.Fatal("a refusal was read as a port")
	} else if !strings.Contains(err.Error(), "refused") {
		t.Fatalf("it said: %v", err)
	}
}

func TestNoRouterAtAll(t *testing.T) {
	was := defaultGateway
	defaultGateway = func() (string, error) { return "127.0.0.1", nil }
	wasPort := natPMPTestPort
	natPMPTestPort = 1 // (nothing listens there)
	defer func() { defaultGateway, natPMPTestPort = was, wasPort }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := pmpMap(ctx, 7722); err == nil {
		t.Fatal("a port came from nowhere")
	}
}

// what a gateway's answers look like, read without one
func TestReadingWhatAGatewaySays(t *testing.T) {
	msg := "HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=1800\r\nLOCATION: http://192.168.178.1:49000/igddesc.xml\r\n" +
		"ST: urn:schemas-upnp-org:service:WANIPConnection:1\r\n\r\n"
	if got := ssdpLocation(msg); got != "http://192.168.178.1:49000/igddesc.xml" {
		t.Fatalf("the gateway's address read as %q", got)
	}
	if got := ssdpLocation("HTTP/1.1 200 OK\r\nST: nothing\r\n\r\n"); got != "" {
		t.Fatalf("an answer without one gave %q", got)
	}
	soap := `<?xml version="1.0"?><s:Envelope><s:Body><u:GetExternalIPAddressResponse>` +
		`<NewExternalIPAddress>81.2.3.4</NewExternalIPAddress></u:GetExternalIPAddressResponse></s:Body></s:Envelope>`
	if got := xmlValue(soap, "NewExternalIPAddress"); got != "81.2.3.4" {
		t.Fatalf("the address read as %q", got)
	}
	if got := xmlValue(soap, "NewNothing"); got != "" {
		t.Fatalf("a field that is not there read as %q", got)
	}
}

func TestTheDefaultRouteIsReadFromTheSystem(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "route")
	// as /proc/net/route writes it on the Push (little endian, hex)
	os.WriteFile(p, []byte("Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\n"+
		"eth0\t00000000\t0102A8C0\t0003\t0\t0\t0\t00000000\n"), 0o644) //nolint:errcheck
	was := procRoute
	procRoute = p
	defer func() { procRoute = was }()
	gw, err := gatewayFromProc()
	if err != nil {
		t.Fatal(err)
	}
	if gw != "192.168.2.1" {
		t.Fatalf("the gateway read as %s", gw)
	}
}

// a deployment that is told not to map a port asks for none
func TestPortMappingCanBeSwitchedOff(t *testing.T) {
	t.Setenv("PUNG_NO_PORTMAP", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := mapPort(ctx, 7722); err == nil {
		t.Fatal("it asked the router all the same")
	}
}

// Against the router this machine is actually behind. Read only: it looks
// for a gateway that speaks UPnP or NAT-PMP and asks what address the world
// sees. Nothing is mapped. Run on purpose:
//
//	PUNG_REAL_ROUTER=1 go test -run TestWhatThisRouterOffers -v .
func TestWhatThisRouterOffers(t *testing.T) {
	if os.Getenv("PUNG_REAL_ROUTER") != "1" {
		t.Skip("the real router is asked only on purpose (PUNG_REAL_ROUTER=1)")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if gw, err := defaultGateway(); err == nil {
		t.Logf("the default route goes through %s", gw)
		if a, err := pmpPublicAddress(ctx); err == nil {
			t.Logf("NAT-PMP: it says the world sees %s", a)
		} else {
			t.Logf("NAT-PMP: %v", err)
		}
	} else {
		t.Logf("the default route: %v", err)
	}
	d, err := upnpFind(ctx)
	if err != nil {
		t.Logf("UPnP: %v", err)
		return
	}
	t.Logf("UPnP: a gateway at %s (%s)", d.control, d.service)
	raw, err := upnpCall(ctx, d, "GetExternalIPAddress", "")
	if err != nil {
		t.Logf("UPnP: asking for the address: %v", err)
		return
	}
	t.Logf("UPnP: the world sees %s", xmlValue(raw, "NewExternalIPAddress"))
}
