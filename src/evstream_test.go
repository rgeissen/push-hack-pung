package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// dialSocket: a page's WebSocket, as a browser opens it
func dialSocket(t *testing.T, srv *httptest.Server, origin string) (net.Conn, *bufio.Reader, string) {
	t.Helper()
	c, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(10 * time.Second)) //nolint:errcheck
	fmt.Fprintf(c, "GET /s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nOrigin: %s\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n",
		srv.Listener.Addr(), origin)
	r := bufio.NewReader(c)
	resp, err := http.ReadResponse(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode == 101 && resp.Header.Get("Sec-WebSocket-Accept") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" { // (RFC 6455's own example)
		t.Fatalf("the answer to the key: %s", resp.Header.Get("Sec-WebSocket-Accept"))
	}
	return c, r, resp.Status
}

func readSocket(t *testing.T, r *bufio.Reader) (byte, string) {
	t.Helper()
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, ""
	}
	n := uint64(h[1])
	switch n {
	case 126:
		var l [2]byte
		io.ReadFull(r, l[:]) //nolint:errcheck
		n = uint64(binary.BigEndian.Uint16(l[:]))
	case 127:
		var l [8]byte
		io.ReadFull(r, l[:]) //nolint:errcheck
		n = binary.BigEndian.Uint64(l[:])
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		t.Fatal(err)
	}
	return h[0] & 15, string(b)
}

// A page's stream over a WebSocket: every size of a frame whole and in order, a ping answered, the page's going known at
// once; another site's page is not answered, and one that asks for events has them.
func TestAPagesStreamOverAWebSocket(t *testing.T) {
	gone := make(chan bool, 4)
	sizes := []int{0, 100, 125, 126, 5000, 65535, 65536, 300000}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e := openEvents(w, r)
		if e == nil {
			return
		}
		defer e.close()
		for _, n := range sizes {
			e.say("frame", []byte(strings.Repeat("x", n)))
		}
		select {
		case <-e.done:
			gone <- true
		case <-time.After(8 * time.Second):
			gone <- false
		}
	}))
	defer srv.Close()
	c, r, st := dialSocket(t, srv, srv.URL)
	if !strings.HasPrefix(st, "101") {
		t.Fatalf("a page of its own: %s", st)
	}
	for _, n := range sizes {
		if op, m := readSocket(t, r); op != 1 || m != "frame\n"+strings.Repeat("x", n) {
			t.Fatalf("a message of %d: kind %d, %d long", n, op, len(m))
		}
	}
	c.Write([]byte{0x89, 0x82, 1, 2, 3, 4, 'h' ^ 1, 'i' ^ 2}) //nolint:errcheck
	if op, m := readSocket(t, r); op != 10 || m != "hi" {
		t.Fatalf("a ping is answered with %d %q", op, m)
	}
	c.Close()
	if !<-gone {
		t.Fatal("its page went, and the stream did not end")
	}
	if _, _, st := dialSocket(t, srv, "https://elsewhere.example"); !strings.HasPrefix(st, "403") {
		t.Fatalf("another site's page: %s", st)
	}
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 21)
	io.ReadFull(resp.Body, b) //nolint:errcheck
	resp.Body.Close()
	if string(b) != "event: frame\ndata: \n\n" || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("as events: %q", b)
	}
	if !<-gone {
		t.Fatal("the events' page went, and the stream did not end")
	}
}
