package main

import "testing"

func TestStyledCloseGuard(t *testing.T) {
	var guard closeGuard
	if block, token := guard.request(false); block || token != "" {
		t.Fatal("empty app should close immediately")
	}
	block, first := guard.request(true)
	if !block || first == "" {
		t.Fatal("work requires confirmation")
	}
	if _, repeat := guard.request(true); repeat != first {
		t.Fatal("repeated close should reuse pending request")
	}
	if guard.approve("wrong") || guard.approve("") {
		t.Fatal("unrequested confirmation accepted")
	}
	guard.dismiss(first)
	if guard.approve(first) {
		t.Fatal("cancelled confirmation accepted")
	}
	_, second := guard.request(true)
	if first == second {
		t.Fatal("cancel must invalidate prior request")
	}
	guard.dismiss(first)
	if !guard.approve(second) {
		t.Fatal("current explicit confirmation rejected")
	}
	if guard.approve(second) {
		t.Fatal("confirmation reused")
	}
	if block, token := guard.request(true); block || token != "" {
		t.Fatal("confirmed quit must bypass second prompt")
	}
}
