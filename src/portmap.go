package main

// portmap.go: a port of this deployment's own on the router, asked for by
// the deployment itself (docs/OPEN-NETWORK.md).
//
// The owner's rule for an install is that nobody touches their router
// ("frictionless install", 2026-11-27). A member of the network that cannot
// be called can still take what it wants, but it can give nothing back, and
// a network where only the seeders answer is not one. So Pung asks the
// router for a port, in the two ways a home router may listen:
//
//	UPnP IGD    found by a multicast on the network (SSDP), then SOAP
//	NAT-PMP     a short message to the gateway (RFC 6886), where it is known
//
// Both are refused by most routers unless their player has allowed it, and
// then nothing is lost: the deployment calls out and takes, and the ones
// that can be called serve. What the router answered is on Pung's page, in
// plain words, so a player who wants to give back knows what to switch on.
//
// Nothing here is ever done unless the network is on. A mapping is asked
// for with a lifetime and renewed; when Pung ends or the network is
// switched off, it is given back.

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	portMapLife   = 2 * time.Hour
	portMapRenew  = 90 * time.Minute
	portMapWait   = 4 * time.Second
	portMapName   = "Pung (open instrument network)"
	ssdpAddress   = "239.255.255.250:1900"
	igdWANIP      = "urn:schemas-upnp-org:service:WANIPConnection:1"
	igdWANPPP     = "urn:schemas-upnp-org:service:WANPPPConnection:1"
	natPMPPort    = 5351 // where a router listens for NAT-PMP
	portMapNoWay  = "the router did not offer a port"
	portMapNoRoom = "the router has no port to give"
)

// portMapping: what the router gave
type portMapping struct {
	External string    // the address the world reaches this deployment at (host:port)
	How      string    // "upnp" | "nat-pmp"
	Port     int       // the external port
	Until    time.Time // when it has to be renewed
}

// mapPort: a port on the router for this deployment's own port. The two
// ways are tried in turn; the first that answers wins.
func mapPort(ctx context.Context, internal int) (*portMapping, error) {
	if internal <= 0 {
		return nil, errors.New("this deployment listens on no port")
	}
	if os.Getenv("PUNG_NO_PORTMAP") == "1" {
		return nil, errors.New("port mapping is switched off here")
	}
	var last error = errors.New(portMapNoWay)
	if m, err := upnpMap(ctx, internal); err == nil {
		return m, nil
	} else {
		last = err
	}
	if m, err := pmpMap(ctx, internal); err == nil {
		return m, nil
	} else if last == nil || strings.Contains(last.Error(), portMapNoWay) {
		last = err
	}
	return nil, last
}

// unmapPort: the port is given back (Pung is ending, or the network was
// switched off). A router that is not asked keeps it until its lifetime is
// over, which is why the lifetime is short.
func unmapPort(ctx context.Context, m *portMapping, internal int) {
	if m == nil {
		return
	}
	switch m.How {
	case "upnp":
		if d, err := upnpFind(ctx); err == nil {
			upnpCall(ctx, d, "DeletePortMapping", fmt.Sprintf(
				"<NewRemoteHost></NewRemoteHost><NewExternalPort>%d</NewExternalPort><NewProtocol>TCP</NewProtocol>", m.Port)) //nolint:errcheck
		}
	case "nat-pmp":
		pmpRequest(ctx, internal, m.Port, 0) //nolint:errcheck
	}
}

// ---- UPnP IGD ----------------------------------------------------------------

type upnpDevice struct {
	control string // the service's control address
	service string
}

// upnpFind: the router's internet gateway, by a multicast on this network
func upnpFind(ctx context.Context) (*upnpDevice, error) {
	conn, err := net.ListenPacket("udp4", ":0")
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	addr, err := net.ResolveUDPAddr("udp4", ssdpAddress)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(portMapWait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetDeadline(deadline) //nolint:errcheck
	for _, target := range []string{igdWANIP, igdWANPPP, "urn:schemas-upnp-org:device:InternetGatewayDevice:1"} {
		msg := "M-SEARCH * HTTP/1.1\r\nHOST: " + ssdpAddress + "\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: " + target + "\r\n\r\n"
		conn.WriteTo([]byte(msg), addr) //nolint:errcheck
	}
	buf := make([]byte, 4096)
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			return nil, errors.New(portMapNoWay)
		}
		loc := ssdpLocation(string(buf[:n]))
		if loc == "" {
			continue
		}
		if d, err := upnpServices(ctx, loc); err == nil {
			return d, nil
		}
	}
}

// ssdpLocation: the LOCATION of an answer to the search
func ssdpLocation(msg string) string {
	for _, line := range strings.Split(msg, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), "location") {
			continue
		}
		v = strings.TrimSpace(v)
		// (the value holds a colon of its own: http://…)
		if i := strings.Index(line, ":"); i >= 0 {
			v = strings.TrimSpace(line[i+1:])
		}
		if strings.HasPrefix(strings.ToLower(v), "http://") {
			return v
		}
	}
	return ""
}

// upnpServices: the gateway's description, and the service that maps ports
func upnpServices(ctx context.Context, location string) (*upnpDevice, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", location, nil)
	if err != nil {
		return nil, err
	}
	res, err := (&http.Client{Timeout: portMapWait}).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Device struct {
			List []upnpXMLDevice `xml:"deviceList>device"`
		} `xml:"device"`
	}
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	base := location
	if i := strings.Index(location[len("http://"):], "/"); i >= 0 {
		base = location[:len("http://")+i]
	}
	if s := findWANService(doc.Device.List); s != nil {
		return &upnpDevice{control: joinURL(base, s.ControlURL), service: s.Type}, nil
	}
	return nil, errors.New(portMapNoWay)
}

type upnpXMLDevice struct {
	Type     string           `xml:"deviceType"`
	Services []upnpXMLService `xml:"serviceList>service"`
	List     []upnpXMLDevice  `xml:"deviceList>device"`
}

type upnpXMLService struct {
	Type       string `xml:"serviceType"`
	ControlURL string `xml:"controlURL"`
}

func findWANService(list []upnpXMLDevice) *upnpXMLService {
	for i := range list {
		for j := range list[i].Services {
			s := &list[i].Services[j]
			if s.Type == igdWANIP || s.Type == igdWANPPP {
				return s
			}
		}
		if s := findWANService(list[i].List); s != nil {
			return s
		}
	}
	return nil
}

func joinURL(base, path string) string {
	if strings.HasPrefix(path, "http://") {
		return path
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return strings.TrimSuffix(base, "/") + path
}

// upnpCall: one SOAP call to the gateway
func upnpCall(ctx context.Context, d *upnpDevice, action, args string) (string, error) {
	body := `<?xml version="1.0"?>` +
		`<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/">` +
		`<s:Body><u:` + action + ` xmlns:u="` + d.service + `">` + args + `</u:` + action + `></s:Body></s:Envelope>`
	req, err := http.NewRequestWithContext(ctx, "POST", d.control, bytes.NewReader([]byte(body)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"`+d.service+`#`+action+`"`)
	res, err := (&http.Client{Timeout: portMapWait + time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != 200 {
		return string(raw), fmt.Errorf("the router answered %d", res.StatusCode)
	}
	return string(raw), nil
}

// upnpMap: ask the gateway for a port, and read back the address the world
// sees. The same port as inside where the router allows it.
func upnpMap(ctx context.Context, internal int) (*portMapping, error) {
	d, err := upnpFind(ctx)
	if err != nil {
		return nil, err
	}
	me, err := localIPTowards(d.control)
	if err != nil {
		return nil, err
	}
	args := func(external int) string {
		return fmt.Sprintf("<NewRemoteHost></NewRemoteHost><NewExternalPort>%d</NewExternalPort><NewProtocol>TCP</NewProtocol>"+
			"<NewInternalPort>%d</NewInternalPort><NewInternalClient>%s</NewInternalClient><NewEnabled>1</NewEnabled>"+
			"<NewPortMappingDescription>%s</NewPortMappingDescription><NewLeaseDuration>%d</NewLeaseDuration>",
			external, internal, me, portMapName, int(portMapLife/time.Second))
	}
	external := internal
	if _, err := upnpCall(ctx, d, "AddPortMapping", args(external)); err != nil {
		// taken by something else: one of our own, a few above
		ok := false
		for try := 1; try <= 4 && !ok; try++ {
			external = internal + try*100
			if _, err2 := upnpCall(ctx, d, "AddPortMapping", args(external)); err2 == nil {
				ok = true
			}
		}
		if !ok {
			return nil, errors.New(portMapNoRoom)
		}
	}
	ip := ""
	if raw, err := upnpCall(ctx, d, "GetExternalIPAddress", ""); err == nil {
		ip = xmlValue(raw, "NewExternalIPAddress")
	}
	if ip == "" {
		return nil, errors.New("the router gave a port and no address")
	}
	return &portMapping{External: net.JoinHostPort(ip, strconv.Itoa(external)), How: "upnp",
		Port: external, Until: time.Now().Add(portMapLife)}, nil
}

// xmlValue: the text of the first element of that name
func xmlValue(doc, name string) string {
	open, close := "<"+name+">", "</"+name+">"
	i := strings.Index(doc, open)
	if i < 0 {
		return ""
	}
	j := strings.Index(doc[i:], close)
	if j < 0 {
		return ""
	}
	return strings.TrimSpace(doc[i+len(open) : i+j])
}

// ---- NAT-PMP (RFC 6886) --------------------------------------------------------

// pmpPublicAddress: what the router says the world sees, asked without
// mapping anything (it also says whether the router speaks NAT-PMP at all)
func pmpPublicAddress(ctx context.Context) (string, error) {
	gw, err := defaultGateway()
	if err != nil {
		return "", err
	}
	conn, err := net.Dial("udp4", net.JoinHostPort(gw, strconv.Itoa(natPMPTestPort)))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	deadline := time.Now().Add(portMapWait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetDeadline(deadline) //nolint:errcheck
	if _, err := conn.Write([]byte{0, 0}); err != nil {
		return "", err
	}
	buf := make([]byte, 16)
	n, err := conn.Read(buf)
	if err != nil || n < 12 || buf[1] != 128 {
		return "", errors.New(portMapNoWay)
	}
	return net.IPv4(buf[8], buf[9], buf[10], buf[11]).String(), nil
}

// pmpMap: the gateway is asked for the same port outside as inside
func pmpMap(ctx context.Context, internal int) (*portMapping, error) {
	ip, err := pmpRequest(ctx, internal, internal, int(portMapLife/time.Second))
	if err != nil {
		return nil, err
	}
	return &portMapping{External: net.JoinHostPort(ip.addr, strconv.Itoa(ip.external)), How: "nat-pmp",
		Port: ip.external, Until: time.Now().Add(time.Duration(ip.life) * time.Second)}, nil
}

type pmpAnswer struct {
	addr     string
	external int
	life     int
}

// natPMPTestPort: where the router is asked (a test puts a stand-in router
// on a port of its own; a real one is always at 5351)
var natPMPTestPort = natPMPPort

// procRoute: where the default route is read (a test writes its own)
var procRoute = "/proc/net/route"

// pmpRequest: one NAT-PMP mapping request to the gateway (life 0: give it back)
func pmpRequest(ctx context.Context, internal, external, life int) (*pmpAnswer, error) {
	gw, err := defaultGateway()
	if err != nil {
		return nil, err
	}
	conn, err := net.Dial("udp4", net.JoinHostPort(gw, strconv.Itoa(natPMPTestPort)))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	deadline := time.Now().Add(portMapWait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetDeadline(deadline) //nolint:errcheck

	// the public address first (opcode 0), which also says the router speaks it
	if _, err := conn.Write([]byte{0, 0}); err != nil {
		return nil, err
	}
	buf := make([]byte, 16)
	n, err := conn.Read(buf)
	if err != nil || n < 12 || buf[0] != 0 || buf[1] != 128 {
		return nil, errors.New(portMapNoWay)
	}
	if code := int(buf[2])<<8 | int(buf[3]); code != 0 {
		return nil, fmt.Errorf("the router answered %d", code)
	}
	addr := net.IPv4(buf[8], buf[9], buf[10], buf[11]).String()

	// then the mapping (opcode 2: TCP)
	req := make([]byte, 12)
	req[0], req[1] = 0, 2
	req[4], req[5] = byte(internal>>8), byte(internal)
	req[6], req[7] = byte(external>>8), byte(external)
	req[8] = byte(life >> 24)
	req[9] = byte(life >> 16)
	req[10] = byte(life >> 8)
	req[11] = byte(life)
	if _, err := conn.Write(req); err != nil {
		return nil, err
	}
	ans := make([]byte, 16)
	n, err = conn.Read(ans)
	if err != nil || n < 16 || ans[1] != 130 {
		return nil, errors.New(portMapNoWay)
	}
	if code := int(ans[2])<<8 | int(ans[3]); code != 0 {
		return nil, fmt.Errorf("the router refused the port (%d)", code)
	}
	got := int(ans[10])<<8 | int(ans[11])
	gotLife := int(ans[12])<<24 | int(ans[13])<<16 | int(ans[14])<<8 | int(ans[15])
	if gotLife <= 0 {
		gotLife = int(portMapLife / time.Second)
	}
	return &pmpAnswer{addr: addr, external: got, life: gotLife}, nil
}

// defaultGateway: the router of this machine's default route. Read from the
// system, never guessed from an address.
var defaultGateway = func() (string, error) {
	if gw := os.Getenv("PUNG_GATEWAY"); gw != "" {
		return gw, nil
	}
	if gw, err := gatewayFromProc(); err == nil {
		return gw, nil
	}
	return gatewayFromRoute()
}

// gatewayFromProc: Linux (the Push)
func gatewayFromProc() (string, error) {
	raw, err := os.ReadFile(procRoute)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(string(raw), "\n")[1:] {
		f := strings.Fields(line)
		if len(f) < 3 || f[1] != "00000000" {
			continue
		}
		v, err := strconv.ParseUint(f[2], 16, 32)
		if err != nil {
			continue
		}
		// (little endian, as /proc writes it)
		return net.IPv4(byte(v), byte(v>>8), byte(v>>16), byte(v>>24)).String(), nil
	}
	return "", errors.New("no default route")
}

// localIPTowards: which of this machine's addresses reaches that host (the
// router wants to be told where to send what it maps)
func localIPTowards(url string) (string, error) {
	host := url
	host = strings.TrimPrefix(host, "http://")
	if i := strings.IndexAny(host, "/"); i >= 0 {
		host = host[:i]
	}
	if _, _, err := net.SplitHostPort(host); err != nil {
		host = net.JoinHostPort(host, "80")
	}
	c, err := net.DialTimeout("udp4", host, portMapWait)
	if err != nil {
		return "", err
	}
	defer c.Close()
	h, _, err := net.SplitHostPort(c.LocalAddr().String())
	return h, err
}

// gatewayFromRoute: a Mac (and anything else with the route command). Read
// only: it asks the system where the default route goes.
func gatewayFromRoute() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "route", "-n", "get", "default").Output()
	if err != nil {
		return "", errors.New("no default route")
	}
	for _, line := range strings.Split(string(out), "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(k) != "gateway" {
			continue
		}
		if ip := net.ParseIP(strings.TrimSpace(v)); ip != nil && ip.To4() != nil {
			return ip.String(), nil
		}
	}
	return "", errors.New("no default route")
}

// ---- the network's side ---------------------------------------------------

// keepReachable: while the network is on and this deployment listens, it
// asks the router for a port and keeps it. What the router said is on the
// page, whatever it was.
func (n *network) keepReachable(ctx context.Context) {
	defer close(n.mapDone)
	var have *portMapping
	give := func() {
		if have == nil {
			return
		}
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		unmapPort(c, have, n.port)
		cancel()
		have = nil
		n.mu.Lock()
		n.mapped, n.public = "", ""
		n.mu.Unlock()
	}
	defer give()
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		switch {
		case !n.live() || n.port == 0:
			give()
		case have == nil || time.Until(have.Until) < portMapLife-portMapRenew:
			c, cancel := context.WithTimeout(ctx, 20*time.Second)
			m, err := mapPort(c, n.port)
			cancel()
			n.mu.Lock()
			if err != nil {
				n.mapped = "no: " + err.Error()
			} else {
				n.mapped, n.public = m.How+" "+m.External, m.External
			}
			n.mu.Unlock()
			if err == nil {
				if have == nil {
					log.Printf("network: the router gave this deployment %s (%s)", m.External, m.How)
				}
				have = m
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
