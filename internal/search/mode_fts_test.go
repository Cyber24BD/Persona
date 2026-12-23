//go:build sqlite_fts5

package search

import "testing"

func TestFTSModeMatchesBuildTag(t *testing.T) {
	st := newTestStore(t, false)
	svc := New(st)
	if err := svc.Ensure(); err != nil {
		t.Fatal(err)
	}
	if !svc.FTSEnabled() {
		t.Fatal("expected FTS5 to be enabled with the sqlite_fts5 tag")
	}
}
