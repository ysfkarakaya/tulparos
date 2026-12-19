package webmail

import (
	"github.com/emersion/go-imap/v2"
	"testing"
)

func TestIMAPPageBoundary(t *testing.T) {
	ids := make([]imap.UID, 85)
	for i := range ids {
		ids[i] = imap.UID(i + 1)
	}
	seen := map[imap.UID]bool{}
	for i, n := range []int{30, 30, 25, 0} {
		page := imapPage(ids, i+1, 30)
		if len(page) != n {
			t.Fatal(i, len(page))
		}
		for _, id := range page {
			if seen[id] {
				t.Fatal(id)
			}
			seen[id] = true
		}
	}
	if len(seen) != 85 {
		t.Fatal(len(seen))
	}
}
