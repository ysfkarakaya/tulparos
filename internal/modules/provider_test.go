package modules

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestProviderDeletion(t *testing.T) {
	h, u, domain := schedulerFixture(t)
	ctx := t.Context()
	var status atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/token" {
			_, _ = io.WriteString(w, `{"access_token":"fixture"}`)
			return
		}
		w.WriteHeader(int(status.Load()))
	}))
	defer srv.Close()
	for _, provider := range []string{"STALWART", "SFTPGO"} {
		t.Setenv("TULPAR_"+provider+"_URL", srv.URL)
		t.Setenv("TULPAR_"+provider+"_PASS", "fixture")
	}
	h.SetSandboxMode(false)
	for _, code := range []int32{http.StatusNotFound, http.StatusNoContent} {
		status.Store(http.StatusCreated)
		box, err := h.CreateMailbox(ctx, domain, "contact", "ExamplePass#42", 100, 30, "")
		if err != nil {
			t.Fatal(err)
		}
		acc, err := h.CreateSFTP(ctx, u, domain, "filesuser", "ExamplePass#42", 100, false)
		if err != nil {
			t.Fatal(err)
		}
		status.Store(http.StatusServiceUnavailable)
		if h.DeleteMailbox(ctx, box.ID) == nil || h.DeleteSFTP(ctx, acc.ID) == nil {
			t.Fatal("provider failure ignored")
		}
		if boxes, err := h.ListMailboxes(ctx, domain.ID); err != nil || len(boxes) != 1 {
			t.Fatal("mailbox lost after failure", err)
		}
		if accounts, err := h.ListSFTP(ctx, u); err != nil || len(accounts) != 1 {
			t.Fatal("SFTP account lost after failure", err)
		}
		status.Store(code)
		if err := h.DeleteMailbox(ctx, box.ID); err != nil {
			t.Fatal(err)
		}
		if err := h.DeleteSFTP(ctx, acc.ID); err != nil {
			t.Fatal(err)
		}
	}
}
