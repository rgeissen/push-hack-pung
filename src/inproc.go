package main

// inproc.go: Pung's page served inside the process, with no socket (docs/PUNG-IOS.md, "The design", 2). On an iPad the
// Pung Rack's window and the app's are web views that reach Pung through a URL scheme handler (pung://): each request
// goes to Pung's own handlers here, and the answer comes back as it is written, chunk by chunk, so the endless answers
// (the live pictures, a window's frames: Server-Sent Events) stream as they do over a socket. Only the process's own
// web views can reach a scheme handler, so the guard against other origins and machines (guard.go) has nothing to
// guard here: the handlers are called inside it, as from this machine. No port is opened on an iPad (pageListens).

import (
	"bytes"
	"context"
	"net/http"
	"sync"
	"sync/atomic"
)

// inProcKey: a request came through the in-process door (inProcess)
type inProcKey struct{}

// inProcess: the request came through the in-process door: from the app this Pung runs in, or Pung's own page in it.
// Nothing else reaches that door (a scheme handler serves the process's own web views alone), so it is somebody at
// this machine, as the press on a computer's own page is (peerclaim.go, letInBySignIn).
func inProcess(r *http.Request) bool {
	v, _ := r.Context().Value(inProcKey{}).(bool)
	return v
}

// pageListens: Pung's page has a port of its own (every platform but an iPad: place_ios.go)
var pageListens = true

// inProcHandler: Pung's handlers, for requests from inside the process (set by main once they are all there)
var inProcHandler atomic.Value // http.Handler

type inProcReq struct {
	cancel context.CancelFunc
	mu     sync.Mutex
	cond   *sync.Cond
	head   http.Header
	status int
	headed bool
	chunks [][]byte
	done   bool
}

var inProc struct {
	mu   sync.Mutex
	next int
	m    map[int]*inProcReq
}

// Header, Write, WriteHeader, Flush: the answer as the handler writes it
func (q *inProcReq) Header() http.Header { return q.head }

func (q *inProcReq) WriteHeader(code int) {
	q.mu.Lock()
	if !q.headed {
		q.status, q.headed = code, true
		q.cond.Broadcast()
	}
	q.mu.Unlock()
}

func (q *inProcReq) Write(b []byte) (int, error) {
	q.WriteHeader(http.StatusOK)
	c := append([]byte(nil), b...)
	q.mu.Lock()
	q.chunks = append(q.chunks, c)
	q.cond.Broadcast()
	q.mu.Unlock()
	return len(b), nil
}

func (q *inProcReq) Flush() { q.WriteHeader(http.StatusOK) } // (an event stream says its head before its first event)

// inProcStart: a request begins; its handler runs on its own goroutine. Returns its number, 0 where Pung is not up.
func inProcStart(method, target string, body []byte) int {
	h, _ := inProcHandler.Load().(http.Handler)
	if h == nil {
		return 0
	}
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), inProcKey{}, true))
	req, err := http.NewRequestWithContext(ctx, method, "http://pung.local"+target, bytes.NewReader(body))
	if err != nil {
		cancel()
		return 0
	}
	// (the process's own web view, or the app around it: this machine, as a page on 127.0.0.1 is - pagehome.go,
	// fromThisMachine - so the app's own sign-in lets this iPad into its account, as a computer's does)
	req.RemoteAddr = "127.0.0.1:0"
	q := &inProcReq{cancel: cancel, head: http.Header{}}
	q.cond = sync.NewCond(&q.mu)
	inProc.mu.Lock()
	if inProc.m == nil {
		inProc.m = map[int]*inProcReq{}
	}
	inProc.next++
	id := inProc.next
	inProc.m[id] = q
	inProc.mu.Unlock()
	go func() {
		defer func() {
			if v := recover(); v != nil { // (a handler's panic is that request's, as net/http has it)
				q.WriteHeader(http.StatusInternalServerError)
			}
			q.WriteHeader(http.StatusOK)
			q.mu.Lock()
			q.done = true
			q.cond.Broadcast()
			q.mu.Unlock()
		}()
		h.ServeHTTP(q, req)
	}()
	return id
}

func inProcGet(id int) *inProcReq {
	inProc.mu.Lock()
	defer inProc.mu.Unlock()
	return inProc.m[id]
}

// inProcHead: waits for the answer's status and headers
func inProcHead(id int) (int, http.Header) {
	q := inProcGet(id)
	if q == nil {
		return 0, nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for !q.headed && !q.done { // (ended before its handler said anything: no answer)
		q.cond.Wait()
	}
	return q.status, q.head.Clone()
}

// inProcRead: the next part of the answer, waiting for it; nil, false once the answer is whole
func inProcRead(id int) ([]byte, bool) {
	q := inProcGet(id)
	if q == nil {
		return nil, false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.chunks) == 0 && !q.done {
		q.cond.Wait()
	}
	if len(q.chunks) == 0 {
		return nil, false
	}
	c := q.chunks[0]
	q.chunks = q.chunks[1:]
	return c, true
}

// inProcEnd: the web view is done with it (read to the end, or the page went): the handler is told and it is forgotten
func inProcEnd(id int) {
	inProc.mu.Lock()
	q := inProc.m[id]
	delete(inProc.m, id)
	inProc.mu.Unlock()
	if q != nil {
		q.cancel()
		q.mu.Lock()
		q.done = true
		q.cond.Broadcast()
		q.mu.Unlock()
	}
}
