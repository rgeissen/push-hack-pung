package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// An iPad's web views reach Pung with no socket (inproc.go): a plain answer comes whole, an event stream comes as it is
// written, and a page that goes away ends its handler.
func TestAPageIsServedInTheProcess(t *testing.T) {
	old := inProcHandler.Load()
	defer func() {
		if old != nil {
			inProcHandler.Store(old)
		}
	}()
	ended := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /echo", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintf(w, "%s %s", r.URL.Query().Get("q"), b)
	})
	mux.HandleFunc("GET /missing", http.NotFound)
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.(http.Flusher).Flush()
		for i := 0; ; i++ {
			select {
			case <-r.Context().Done():
				close(ended)
				return
			case <-time.After(5 * time.Millisecond):
			}
			fmt.Fprintf(w, "data: %d\n\n", i)
			w.(http.Flusher).Flush()
		}
	})
	inProcHandler.Store(http.Handler(mux))

	id := inProcStart("POST", "/echo?q=hello", []byte("world"))
	if id == 0 {
		t.Fatal("no request")
	}
	code, h := inProcHead(id)
	var all []byte
	for {
		c, ok := inProcRead(id)
		if !ok {
			break
		}
		all = append(all, c...)
	}
	inProcEnd(id)
	if code != 200 || h.Get("Content-Type") != "text/plain" || string(all) != "hello world" {
		t.Fatalf("plain answer: %d %q %q", code, h.Get("Content-Type"), all)
	}

	id = inProcStart("GET", "/missing", nil)
	if code, _ := inProcHead(id); code != 404 {
		t.Fatalf("missing: %d", code)
	}
	inProcEnd(id)

	id = inProcStart("GET", "/events", nil)
	if code, h := inProcHead(id); code != 200 || h.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("stream head: %d %q", code, h.Get("Content-Type"))
	}
	var got strings.Builder
	for !strings.Contains(got.String(), "data: 2\n") {
		c, ok := inProcRead(id)
		if !ok {
			t.Fatal("the stream ended by itself")
		}
		got.Write(c)
	}
	inProcEnd(id)
	select {
	case <-ended:
	case <-time.After(2 * time.Second):
		t.Fatal("the handler was not told the page went")
	}
	if c, ok := inProcRead(id); ok || c != nil {
		t.Fatal("an ended request still answers")
	}
	inProc.mu.Lock()
	n := len(inProc.m)
	inProc.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d requests remembered after their end", n)
	}
}
