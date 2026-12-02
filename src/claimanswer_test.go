package main

import (
	"encoding/json"
	"testing"
	"time"
)

// The answer file is the press at a machine where Pung has no view (a Move):
// a fresh yes for the account the question names lets it in, a no refuses
// it for half an hour, and an answer for another account, a stale one or an
// unreadable one does nothing to the claim that stands.
func TestTheAnswerFileIsThePress(t *testing.T) {
	now := time.Now()
	raw := func(account string, yes bool, at time.Time) []byte {
		b, _ := json.Marshal(claimAnswer{Account: account, Yes: yes, T: at.Unix()})
		return b
	}
	c := newClaims(t.TempDir())
	c.wants("acct-a", "Rainer")
	// another account's yes, an old yes, a yes from the future, rubbish: the question stands
	for name, b := range map[string][]byte{
		"another account": raw("acct-b", true, now),
		"stale":           raw("acct-a", true, now.Add(-answerFresh-time.Second)),
		"from the future": raw("acct-a", true, now.Add(answerFresh+time.Second)),
		"no time":         []byte(`{"account":"acct-a","yes":true}`),
		"rubbish":         []byte(`{`),
	} {
		if _, _, took := answerClaim(c, b, now); took {
			t.Errorf("%s: taken as the press", name)
		}
		if c.waiting() == nil || c.allows("acct-a") {
			t.Fatalf("%s: the claim did not stand after it", name)
		}
	}
	// the yes
	if a, yes, took := answerClaim(c, raw("acct-a", true, now), now); !took || !yes || a != "acct-a" {
		t.Fatalf("a fresh yes for the account shown: %q %v %v", a, yes, took)
	}
	if !c.allows("acct-a") || c.waiting() != nil {
		t.Fatal("the account was not let in by the yes")
	}
	// the no, on a second deployment
	c2 := newClaims(t.TempDir())
	c2.wants("acct-a", "")
	if a, yes, took := answerClaim(c2, raw("acct-a", false, now), now); !took || yes || a != "acct-a" {
		t.Fatalf("a no: %q %v %v", a, yes, took)
	}
	if c2.allows("acct-a") || !c2.refusedLately("acct-a") || c2.waiting() != nil {
		t.Fatal("a no did not refuse the account for a while")
	}
	// an answer with no question standing
	if _, _, took := answerClaim(c2, raw("acct-a", true, now), now); took {
		t.Fatal("an answer with nothing waiting was taken")
	}
}
