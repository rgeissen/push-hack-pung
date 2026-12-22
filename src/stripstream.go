package main

// stripstream.go: every strip of a page over one stream.
//
// A window has a stream of its own (winview.go). A page of strips would have one each, and a browser opens no more than
// six connections to one host at a time: with the sixth strip nothing else of the page would get through any more. So a
// page of strips opens one stream and says which strips it wants on it; what a strip's view sends comes named for it.
//
//	GET  /api/devices/{n}/strips/stream?page=<name>   the page's stream. First "page"; it says then what it wants
//	POST /api/devices/{n}/strips/stream               {"page": name, "strips": ["osc~3", ...]}: all it wants now
//
// A strip is asked for as <compartment>~<number>, the number the page's own: a strip closed and opened again is another
// one, and gets the whole of its frame. Its events are named <compartment>~<number>|frame, |hit, |strips.

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
)

const stripsAtOnce = 64 // (more strips than any instrument has compartments is not a page)

// stripPage: one page's stream
type stripPage struct {
	h *Host
	d *device

	wmu sync.Mutex // one event at a time
	w   http.ResponseWriter
	fl  http.Flusher

	mu   sync.Mutex
	over bool
	subs map[string]*stripSub
	wg   sync.WaitGroup
	gone chan struct{} // closed when the device is gone
	once sync.Once
}

type stripSub struct {
	wv   *winView
	sub  *winSub
	done chan struct{}
}

func (p *stripPage) say(event string, data []byte) {
	p.wmu.Lock()
	defer p.wmu.Unlock()
	p.w.Write([]byte("event: " + event + "\ndata: ")) //nolint:errcheck
	p.w.Write(data)                                   //nolint:errcheck
	p.w.Write([]byte("\n\n"))                         //nolint:errcheck
	p.fl.Flush()
}

// want: these strips from now on, and no others
func (p *stripPage) want(keys []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.over {
		return
	}
	now := map[string]bool{}
	for _, k := range keys {
		now[k] = true
	}
	for k, s := range p.subs {
		if !now[k] {
			close(s.done)
			delete(p.subs, k)
		}
	}
	for k := range now {
		if p.subs[k] != nil {
			continue
		}
		id := k
		if i := strings.LastIndexByte(k, '~'); i > 0 {
			id = k[:i]
		}
		wv := p.h.winViewOf(p.d, id)
		p.h.stripsLook(wv)
		s := &stripSub{wv: wv, sub: wv.join(false), done: make(chan struct{})}
		p.subs[k] = s
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			defer s.wv.leave(s.sub)
			for {
				select {
				case <-s.done:
					return
				case m, ok := <-s.sub.ch:
					if !ok {
						p.once.Do(func() { close(p.gone) }) // (its device is gone)
						return
					}
					p.say(k+"|"+m.event, m.data)
				}
			}
		}()
	}
}

func (p *stripPage) end() {
	p.mu.Lock()
	p.over = true
	for k, s := range p.subs {
		close(s.done)
		delete(p.subs, k)
	}
	p.mu.Unlock()
	p.wg.Wait() // (nothing writes to an answer that is over)
}

// stripPages: the pages with a stream open, by the name each gave itself
type stripPages struct {
	mu sync.Mutex
	by map[string]*stripPage
}

func (h *Host) stripStreamRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/devices/{n}/strips/stream", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		name := r.URL.Query().Get("page")
		flusher, ok := w.(http.Flusher)
		if !ok || name == "" {
			fail(w, 400, "which page? (?page=name)")
			return
		}
		p := &stripPage{h: h, d: d, w: w, fl: flusher, subs: map[string]*stripSub{}, gone: make(chan struct{})}
		h.stripPages.mu.Lock()
		if h.stripPages.by == nil {
			h.stripPages.by = map[string]*stripPage{}
		}
		h.stripPages.by[name] = p
		h.stripPages.mu.Unlock()
		defer func() {
			h.stripPages.mu.Lock()
			if h.stripPages.by[name] == p { // (a page that came back has its new one there)
				delete(h.stripPages.by, name)
			}
			h.stripPages.mu.Unlock()
			p.end()
		}()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(200)
		p.say("page", []byte("{}"))
		select {
		case <-r.Context().Done():
		case <-p.gone:
		}
	})
	mux.HandleFunc("POST /api/devices/{n}/strips/stream", func(w http.ResponseWriter, r *http.Request) {
		d, ok := h.deviceFromPath(w, r)
		if !ok {
			return
		}
		var in struct {
			Page   string   `json:"page"`
			Strips []string `json:"strips"`
		}
		if json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in) != nil || in.Page == "" || len(in.Strips) > stripsAtOnce {
			fail(w, 400, "body must be {\"page\": name, \"strips\": [names]}")
			return
		}
		for _, k := range in.Strips {
			if k == "" || strings.ContainsAny(k, "\r\n|") {
				fail(w, 400, "not a strip: %q", k)
				return
			}
		}
		h.stripPages.mu.Lock()
		p := h.stripPages.by[in.Page]
		h.stripPages.mu.Unlock()
		if p == nil || p.d != d {
			fail(w, 409, "that page has no stream open")
			return
		}
		p.want(in.Strips)
		writeJSON(w, 200, map[string]any{"ok": true})
	})
}
