package ai

import (
	"context"
	"testing"
)

func TestCompleteUsesDefaultProviderWithoutTools(t *testing.T) {
	h := newHarness(t)
	h.fake.next("", sseText("Short summary."))
	out, err := h.svc.Complete(context.Background(), "Be brief.", "Summarize today.")
	if err != nil {
		t.Fatal(err)
	}
	if out != "Short summary." {
		t.Fatalf("unexpected completion: %q", out)
	}
	h.fake.mu.Lock()
	last := h.fake.last
	reqs := h.fake.reqs
	h.fake.mu.Unlock()
	if reqs != 1 || len(last) != 2 || last[0].Role != "system" || last[1].Role != "user" {
		t.Fatalf("unexpected request messages: %+v (reqs=%d)", last, reqs)
	}
}
