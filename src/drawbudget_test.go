package main

import "testing"

// A phone's Pung held to the Push's 14 ms switched Vivace's faceplate off and on again (2026-12-22).
func TestTheDrawBudgetIsTheDeploymentsOwn(t *testing.T) {
	was := here
	defer func() { here = was }()
	here = kindPush
	if drawBudget(false) != ovBudget || drawBudget(true) != ovTakeoverBudget {
		t.Fatal("a Push's budget changed")
	}
	for _, k := range []deploymentKind{kindAndroid, kindIPad} {
		here = k
		if drawBudget(true) <= ovHardBudget {
			t.Fatalf("%s: a faceplate is switched off at %v", k.Name, drawBudget(true))
		}
	}
}
