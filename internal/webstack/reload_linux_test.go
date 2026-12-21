package webstack

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReloadFailureRestoresSite(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "fake-caddy")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n[ \"$1\" = validate ]\n"), 0700); err != nil {
		t.Fatal(err)
	}
	site := filepath.Join(dir, "example.test.caddy")
	if err := os.WriteFile(site, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if ok, err := WriteValidateAndReload(t.Context(), dir, bin, "example.test", "replacement"); err == nil || ok {
		t.Fatal("failed reload reported success")
	}
	if got, err := os.ReadFile(site); err != nil || string(got) != "original" {
		t.Fatal("site not rolled back", err)
	}
}
