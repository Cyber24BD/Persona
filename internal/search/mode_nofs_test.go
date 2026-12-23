//go:build !sqlite_fts5

package search

import "testing"

func TestLikeFallbackModeMatchesBuildTag(t *testing.T) {
	st := newTestStore(t, false)
	svc := New(st)
	if err := svc.Ensure(); err != nil {
		t.Fatal(err)
	}
	if svc.FTSEnabled() {
		t.Fatal("expected LIKE fallback without the sqlite_fts5 tag")
	}
}
