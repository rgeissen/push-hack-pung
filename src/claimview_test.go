package main

// claimview_test.go: the question on the Push's screen, and the press that
// answers it (peerclaim.go, claimview.go).

import (
	"image"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/federico-pepe/ableton-push-hack/core/pmclient"
)

func TestTheClaimScreenKeepsItsText(t *testing.T) {
	initFaces()
	screen := image.Rect(0, 0, scrW, scrH)
	u := &surface{touched: -1, peekEnc: -1, vals: map[string]string{}, view: "chain"}
	for _, c := range []claim{
		{Account: "dc11984826bbb679c04320b27b14ad1c", At: time.Now()},
		{Account: "dc11984826bbb679c04320b27b14ad1c", Nick: "Rainer", At: time.Now()},
		{Account: "a", Nick: "An Account With A Name Far Too Long To Fit On This Screen At All", At: time.Now()},
	} {
		img := newFrame()
		boxes := spy(func() { u.drawClaim(img, &c) })
		what := "the claim screen, " + c.Nick
		within(t, what, boxes, screen)
		apart(t, what, boxes)
		if c.Nick == "Rainer" {
			gallery(t, "claim", img)
		}
	}
}

// The mark is the logo's own: a stem, two bars, the bowl, and the dot in
// its hole. It is drawn from the logo's geometry rather than copied, so it
// is the same shape at any size - and it must stay inside the box it is
// given, or it would run into the words beside it. The text spy says
// nothing about a shape, so this reads the pixels.
func TestThePungMarkIsTheLogosOwn(t *testing.T) {
	initFaces()
	for _, h := range []int{20, 44, 100} {
		img := newFrame()
		rect(img, 0, 0, scrW, scrH, cBlack)
		x, y := 40, 24
		pungMark(img, x, y, h, cBrand, cMod, cBlack)
		ink := image.Rectangle{Min: image.Pt(scrW, scrH)}
		dots := 0
		for py := 0; py < scrH; py++ {
			for px := 0; px < scrW; px++ {
				c := img.NRGBAAt(px, py)
				if c == cBlack {
					continue
				}
				ink = ink.Union(image.Rect(px, py, px+1, py+1))
				if c.B > c.R { // the dot is the only part that is more blue than red
					dots++
				}
			}
		}
		box := image.Rect(x-2, y-2, x+int(float64(h)*0.95)+4, y+h+int(float64(h)*0.2)+4)
		if !ink.In(box) {
			t.Fatalf("the mark at %d covers %v, past %v", h, ink, box)
		}
		if ink.Dx() < h/2 || ink.Dy() < h {
			t.Fatalf("the mark at %d is %dx%d: too small to be the logo", h, ink.Dx(), ink.Dy())
		}
		if dots == 0 {
			t.Fatalf("the mark at %d has no dot", h)
		}
		// the bowl is a HALF turn: nothing of it may be left of the stem
		for py := 0; py < scrH; py++ {
			for px := 0; px < x-2; px++ {
				if img.NRGBAAt(px, py) != cBlack {
					t.Fatalf("the mark at %d draws left of where it was put (%d,%d)", h, px, py)
				}
			}
		}
	}
}

// Every button is held while the question stands, so nothing of the
// player's Set can be changed by a press meant for the question.
func TestTheClaimHoldsEveryButton(t *testing.T) {
	c := newClaims(t.TempDir())
	c.wants("account-1", "Rainer")
	u := &surface{touched: -1, peekEnc: -1, vals: map[string]string{}, view: "chain",
		h: &Host{peers: &peerLayer{claims: c}}}
	if u.claimWaiting() == nil && !pressedHere() {
		t.Fatal("the claim is not shown")
	}
	for n := byte(20); n < 120; n++ {
		if !u.claimButton(n, true) {
			t.Fatalf("button %d was let through while a claim stands", n)
		}
	}
}

// The question comes to the Push's screen by itself, and Live has the Push
// back afterwards (claimArrived, summonForClaim, claimOver). The owner,
// 2026-11-30: "a splash screen that is only visible if pung is running in
// the foreground" - before this, a player who pressed the button on
// pung.live saw nothing on a Push that Live had, until they opened Pung by
// hand. push-manager is a fake here that records what it is asked.
func TestTheClaimBringsPungToTheFrontAndGivesThePushBack(t *testing.T) {
	if pressedHere() {
		t.Skip("on a Mac the question is on the page: nothing comes to any front")
	}
	var mu sync.Mutex
	var asked []string
	pm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			raw, _ := io.ReadAll(r.Body)
			mu.Lock()
			asked = append(asked, r.URL.Path+" "+string(raw))
			mu.Unlock()
		}
		w.WriteHeader(200)
		w.Write([]byte("{}")) //nolint:errcheck
	}))
	defer pm.Close()
	wait := func(what string, want int) []string {
		t.Helper()
		for i := 0; i < 200; i++ {
			mu.Lock()
			n := len(asked)
			mu.Unlock()
			if n >= want {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(asked) != want {
			t.Fatalf("%s: push-manager was asked %v, %d calls expected", what, asked, want)
		}
		return append([]string(nil), asked...)
	}
	newU := func() (*surface, *claimStore) {
		c := newClaims(t.TempDir())
		cl := pmclient.New(pm.URL)
		cl.App = "pung"
		u := &surface{touched: -1, peekEnc: -1, vals: map[string]string{}, view: "chain", pm: cl,
			h: &Host{peers: &peerLayer{claims: c}}}
		u.h.ui = u
		return u, c
	}
	old := claimRead
	claimRead = 20 * time.Millisecond
	defer func() { claimRead = old }()

	// 1. Live has the Push. The question arrives: Pung's view is opened; the
	// player says yes: Live has it back, after the line was read.
	u, c := newU()
	c.wants("account-1", "Rainer")
	u.h.claimArrived()
	got := wait("the question arriving while Live has the Push", 1)
	if !strings.Contains(got[0], "/api/surface/open") || !strings.Contains(got[0], `"id":"pung"`) {
		t.Fatalf("Pung's view was not opened: %v", got)
	}
	u.h.claimArrived() // the page asks again (it does, on every visit): once is enough
	time.Sleep(50 * time.Millisecond)
	wait("asked twice", 1)
	u.focused.Store(true) // push-manager gave Pung the surface
	u.claimButton(claimYes, true)
	if !c.allows("account-1") {
		t.Fatal("yes did not let the account in")
	}
	got = wait("after yes", 2)
	if !strings.Contains(got[1], "/api/surface/leave") || !strings.Contains(got[1], `"to":"live"`) {
		t.Fatalf("the Push did not go back to Live: %v", got)
	}
	if u.claimTook.Load() {
		t.Fatal("the view still thinks it holds the Push for a question")
	}

	// 2. The player is in Pung's view already: nothing is opened, and no
	// is answered without the Push going anywhere.
	mu.Lock()
	asked = nil
	mu.Unlock()
	u, c = newU()
	u.focused.Store(true)
	c.wants("account-2", "")
	u.h.claimArrived()
	u.claimButton(claimNo, true)
	time.Sleep(80 * time.Millisecond)
	wait("a player already in Pung's view", 0)
	if c.waiting() != nil {
		t.Fatal("no did not end the question")
	}

	// 3. Nobody answers: when the question goes stale, Live has the Push back.
	u, c = newU()
	c.wants("account-3", "")
	u.h.claimArrived()
	wait("the question arriving, nobody there", 1)
	u.focused.Store(true)
	c.mu.Lock()
	c.pending.At = time.Now().Add(-claimWait - time.Second)
	c.mu.Unlock()
	if u.claimWaiting() != nil {
		t.Fatal("a stale question is still shown")
	}
	u.claimOver(0) // what render() does when the question is gone and the view came up for it
	got = wait("after the question went stale", 2)
	if !strings.Contains(got[1], "/api/surface/leave") {
		t.Fatalf("the Push did not go back to Live after the question went stale: %v", got)
	}

	// 4. push-manager refuses (another app has the Push): nothing is held,
	// and the question still waits in Pung's view for whoever opens it.
	pm.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "busy", 409) })
	u, c = newU()
	c.wants("account-4", "")
	u.h.claimArrived()
	time.Sleep(100 * time.Millisecond)
	if u.claimTook.Load() {
		t.Fatal("a refused open left the view thinking it holds the Push")
	}
	if c.waiting() == nil {
		t.Fatal("the question was dropped because the view could not come to the front")
	}
}

// A No at the machine holds: the account is not asked for again for a
// while, however often the page asks, and the view is not brought to the
// front for it again. (Before, a No lasted eight seconds: the page with
// Deployments open asked again at its next step, the view took the whole
// surface again, and Live on the Push was unusable while any such tab was
// open - review, 2026-12-01.)
func TestARefusedClaimIsNotAskedAgainAtOnce(t *testing.T) {
	c := newClaims(t.TempDir())
	c.wants("account-1", "Rainer")
	if c.waiting() == nil {
		t.Fatal("nothing waits")
	}
	c.deny()
	c.wants("account-1", "Rainer") // the page's next step
	if c.waiting() != nil {
		t.Fatal("an account said no to was asked for again at once")
	}
	if !c.refusedLately("account-1") {
		t.Fatal("the no is not remembered")
	}
	c.wants("account-2", "Guest") // another account may still ask
	if w := c.waiting(); w == nil || w.Account != "account-2" {
		t.Fatal("another account's question was held back by the first's no")
	}
	// and the no runs out
	c.mu.Lock()
	c.refused["account-1"] = time.Now().Add(-claimRefusedFor - time.Minute)
	c.mu.Unlock()
	c.deny()
	c.wants("account-1", "Rainer")
	if w := c.waiting(); w == nil || w.Account != "account-1" {
		t.Fatal("after the while, the account could not ask again")
	}
}

// A Yes answers the account the screen showed, not a claim that landed
// between the drawing and the press.
func TestAYesAnswersTheAccountShown(t *testing.T) {
	c := newClaims(t.TempDir())
	c.wants("account-1", "Rainer")
	shown := c.waiting().Account
	c.wants("account-2", "Guest") // lands between the drawing and the press
	if _, ok := c.allowAccount(shown); ok {
		t.Fatal("the yes let in an account the screen never showed")
	}
	if c.allows("account-2") || c.allows("account-1") {
		t.Fatal("something was let in")
	}
	// drawn again, pressed again: the one shown is let in
	shown = c.waiting().Account
	if a, ok := c.allowAccount(shown); !ok || a != "account-2" {
		t.Fatalf("the account shown was not let in: %v %q", ok, a)
	}
	// and asking again for the same account does not restart the clock
	c2 := newClaims(t.TempDir())
	c2.wants("account-3", "")
	first := c2.waiting().At
	time.Sleep(5 * time.Millisecond)
	c2.wants("account-3", "Named now")
	if w := c2.waiting(); !w.At.Equal(first) || w.Nick != "Named now" {
		t.Fatalf("a repeated asking restarted the question or lost the name: %+v", w)
	}
}

// The surface's test door never answers the question that lets an account in, and is closed to the network: a guest on
// the Wi-Fi could otherwise press Yes for their own account (the review of 2026-12-09).
func TestTheSurfaceDoorCannotAnswerAClaim(t *testing.T) {
	wasComputer := onComputer // (a Push's question, on whatever system the test runs: on a computer it is answered on the page)
	onComputer = false
	t.Cleanup(func() { onComputer = wasComputer })
	c := newClaims(t.TempDir())
	c.wants("acct-guest", "A Guest")
	u := &surface{h: &Host{peers: &peerLayer{claims: c}}}
	u.focused.Store(true)
	mux := http.NewServeMux()
	u.routes(mux)
	press := func(from string) int {
		r := httptest.NewRequest("POST", "/api/surface/press", strings.NewReader(`{"msg":[176,27,127],"force":true}`))
		r.RemoteAddr = from
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	if code := press("192.168.1.66:40000"); code != 403 || c.allows("acct-guest") {
		t.Fatalf("from the network: %d", code)
	}
	if code := press("127.0.0.1:40000"); code != 403 || c.allows("acct-guest") {
		t.Fatalf("on the machine, with a question standing: %d", code)
	}
}

// A question nobody answered lapses, and the page's own sweep does not raise it again: before, ten minutes after an
// unanswered question the next sweep of an open Deployments tab asked once more and Pung's view took the Push from
// Live again, every ten minutes (the review of 2026-12-09). The player's press asks again at once.
func TestAnUnansweredClaimIsNotRaisedAgainUnasked(t *testing.T) {
	c := newClaims(t.TempDir())
	if !c.ask("account-1", "Rainer", false) || c.waiting() == nil {
		t.Fatal("the first question was not asked")
	}
	if st := c.status(); st["waiting"].(map[string]any)["until"] == nil {
		t.Fatal("the question says nothing of when it goes")
	}
	c.mu.Lock()
	c.pending.At = time.Now().Add(-claimWait - time.Second)
	c.mu.Unlock()
	if c.waiting() != nil {
		t.Fatal("a question past its time still stands")
	}
	if c.ask("account-1", "Rainer", false) || c.waiting() != nil || !c.lapsedLately("account-1") {
		t.Fatal("the page's own sweep raised an unanswered question again")
	}
	if !c.ask("account-1", "Rainer", true) || c.waiting() == nil || c.lapsedLately("account-1") {
		t.Fatal("the player's press did not ask again")
	}
	// another account is not held back by the first's lapse
	c.deny()
	c.mu.Lock()
	c.lapsed = map[string]time.Time{"account-1": time.Now()}
	c.mu.Unlock()
	if !c.ask("account-2", "Guest", false) {
		t.Fatal("another account's question was held back")
	}
}

// The question on the Push says how long it stands (docs/WAITING.md, rule 7).
func TestTheQuestionOnThePushSaysHowLongItStands(t *testing.T) {
	for _, c := range []struct {
		ago  time.Duration
		says string
	}{{time.Second, "THE QUESTION STANDS FOR 10 MIN MORE"}, {9*time.Minute + 30*time.Second, "THE QUESTION STANDS FOR LESS THAN A MINUTE MORE"}, {11 * time.Minute, "THE QUESTION HAS GONE UNANSWERED"}} {
		if got := claimStands(time.Now().Add(-c.ago)); got != c.says {
			t.Fatalf("%v ago: %q, want %q", c.ago, got, c.says)
		}
	}
}
