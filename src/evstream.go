package main

// evstream.go: what a panel's page is told as it happens (its frames, its places, what its host is to set), over a
// WebSocket, or as server-sent events where the page asks for them so.
//
// A browser opens six connections to one address and no more, for all its pages together, and a stream of events holds
// one for as long as its page is there. Live's Max for Live devices are pages of one browser: with the sixth Pung
// instrument in a Set the seventh had no screen, and no press on any of them came through any more, for there was no
// connection left to say it on (2026-12-22; until then every page had a stream of server-sent events). WebSockets are
// not counted among the six. The iPad's page has no address a WebSocket could go to (pung://) and asks as before.
//
// One message is "<event>\n<data>", as text. The page says nothing back: what it has to say it posts.

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// events: one page's stream. say may be called from any goroutine.
type events struct {
	done <-chan struct{} // closed when the page is gone
	mu   sync.Mutex
	over bool
	put  func(event string, data []byte) error
	end  func()
}

func (e *events) say(event string, data []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.over && e.put(event, data) != nil {
		e.over = true
		e.end()
	}
}

// close: nothing is written any more, and a WebSocket is closed (its page asks again)
func (e *events) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.over {
		e.over = true
		e.end()
	}
}

// openEvents: the stream r asks for, or nil where it is not to be had (said to w)
func openEvents(w http.ResponseWriter, r *http.Request) *events {
	if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return openSocket(w, r)
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		fail(w, 500, "streaming not supported")
		return nil
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(200)
	fl.Flush()
	return &events{done: r.Context().Done(), end: func() {}, put: func(event string, data []byte) error {
		_, err := w.Write([]byte("event: " + event + "\ndata: " + string(data) + "\n\n"))
		fl.Flush()
		return err
	}}
}

// a page that takes nothing for this long is gone
const socketWait = 10 * time.Second

func openSocket(w http.ResponseWriter, r *http.Request) *events {
	key := r.Header.Get("Sec-WebSocket-Key")
	if k, err := base64.StdEncoding.DecodeString(key); err != nil || len(k) != 16 || r.Header.Get("Sec-WebSocket-Version") != "13" {
		fail(w, 400, "not a WebSocket this Pung speaks")
		return nil
	}
	// (a browser lets any page open a WebSocket to anywhere, and says which page: only Pung's own is answered)
	if o := r.Header.Get("Origin"); o != "" {
		if u, err := url.Parse(o); err != nil || !strings.EqualFold(u.Host, r.Host) {
			fail(w, 403, "not a page of this Pung's")
			return nil
		}
	}
	conn, buf, err := http.NewResponseController(w).Hijack()
	if err != nil {
		fail(w, 500, "streaming not supported")
		return nil
	}
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	conn.SetDeadline(time.Time{}) //nolint:errcheck
	send := func(b []byte) error {
		conn.SetWriteDeadline(time.Now().Add(socketWait)) //nolint:errcheck
		_, err := conn.Write(b)
		return err
	}
	if send([]byte("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: "+
		base64.StdEncoding.EncodeToString(sum[:])+"\r\n\r\n")) != nil {
		conn.Close()
		return nil
	}
	done := make(chan struct{})
	e := &events{done: done, end: func() { conn.Close() }, put: func(event string, data []byte) error {
		msg := make([]byte, 0, len(event)+1+len(data))
		msg = append(append(append(msg, event...), '\n'), data...)
		return send(socketFrame(1, msg))
	}}
	go func() {
		defer close(done)
		defer e.close()
		socketRead(conn, buf.Reader, func(b []byte) {
			e.mu.Lock()
			if !e.over {
				send(b) //nolint:errcheck
			}
			e.mu.Unlock()
		})
	}()
	return e
}

// socketFrame: one whole message (op 1 text, 8 close, 10 pong), as a server sends it
func socketFrame(op byte, data []byte) []byte {
	b := []byte{0x80 | op}
	switch n := len(data); {
	case n < 126:
		b = append(b, byte(n))
	case n < 1<<16:
		b = binary.BigEndian.AppendUint16(append(b, 126), uint16(n))
	default:
		b = binary.BigEndian.AppendUint64(append(b, 127), uint64(n))
	}
	return append(b, data...)
}

// socketRead: until the page closes or is gone. What it says is read past; a ping is answered.
func socketRead(conn net.Conn, r *bufio.Reader, answer func([]byte)) {
	for {
		var h [2]byte
		if _, err := io.ReadFull(r, h[:]); err != nil {
			return
		}
		op, n := h[0]&15, uint64(h[1]&127)
		switch n {
		case 126:
			var l [2]byte
			if _, err := io.ReadFull(r, l[:]); err != nil {
				return
			}
			n = uint64(binary.BigEndian.Uint16(l[:]))
		case 127:
			return // (a page has nothing of that size to say)
		}
		var mask [4]byte
		if h[1]&128 == 0 { // (a browser masks what it sends: this is none)
			return
		}
		if _, err := io.ReadFull(r, mask[:]); err != nil {
			return
		}
		data := make([]byte, n)
		if _, err := io.ReadFull(r, data); err != nil {
			return
		}
		for i := range data {
			data[i] ^= mask[i&3]
		}
		switch op {
		case 8:
			answer(socketFrame(8, nil))
			return
		case 9:
			if n < 126 {
				answer(socketFrame(10, data))
			}
		}
	}
}
