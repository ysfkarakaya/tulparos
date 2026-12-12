package modules

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type monitorTransport func(*http.Request) (*http.Response, error)

func (f monitorTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestMonitorClockOptIn(t *testing.T) {
	h, _, domain := schedulerFixture(t)
	ctx := t.Context()
	calls := 0
	client := &http.Client{Transport: monitorTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.Host != domain.Name {
			t.Fatal("unexpected destination")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("ok"))}, nil
	})}
	now := time.Now()
	h.checkDueDomains(ctx, now, client)
	if calls != 0 {
		t.Fatal("unexpected check")
	}
	if err := h.SetMonitorEnabled(ctx, domain, true); err != nil {
		t.Fatal(err)
	}
	h.checkDueDomains(ctx, now, client)
	h.checkDueDomains(ctx, now.Add(time.Minute), client)
	if calls != 1 {
		t.Fatal(calls)
	}
	h.checkDueDomains(ctx, now.Add(6*time.Minute), client)
	st, err := h.GetDomainMonitor(ctx, domain)
	if err != nil || st.UptimeChecks != 2 || st.UptimeOK != 2 || st.LastStatusCode != 200 {
		t.Fatal(st, err)
	}
	if err = h.SetMonitorEnabled(ctx, domain, false); err != nil {
		t.Fatal(err)
	}
	h.checkDueDomains(ctx, now.Add(10*time.Minute), client)
	if calls != 2 {
		t.Fatal("disabled monitor ran")
	}
}
