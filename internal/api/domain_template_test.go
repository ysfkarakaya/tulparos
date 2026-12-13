package api

import (
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
)

func TestDomainTemplateIPv4(t *testing.T) {
	srv, cleanup := newTestAPIServer(t)
	defer cleanup()
	setup := doReq(srv, "POST", "/api/v1/auth/setup", "", map[string]any{
		"username": "admin", "email": "admin@example.test", "password": rand.Text() + "aA#1",
	}, nil)
	var auth struct{ Token string }
	if setup.Code != 201 || json.Unmarshal(setup.Body.Bytes(), &auth) != nil || auth.Token == "" {
		t.Fatalf("setup: %d", setup.Code)
	}
	create := doReq(srv, "POST", "/api/v1/domains", auth.Token, map[string]any{"name": "site.test", "runtime_type": "static"}, nil)
	var site struct{ Domain struct{ ID string } }
	if create.Code != 201 || json.Unmarshal(create.Body.Bytes(), &site) != nil || site.Domain.ID == "" {
		t.Fatalf("domain: %d", create.Code)
	}
	path := "/api/v1/domains/" + site.Domain.ID + "/dns"
	for _, ip := range []string{"", "127.0.0.1", "0.0.0.0", "10.0.0.2", "100.64.2.3", "bad", "::1", "169.254.1.1", "224.0.0.1"} {
		r := doReq(srv, "POST", path+"/apply-template", auth.Token, map[string]string{"ip_address": ip}, nil)
		if r.Code != 400 {
			t.Fatalf("%s: %d", ip, r.Code)
		}
	}
	const address = "203.0.113.8"
	r := doReq(srv, "POST", path+"/apply-template", auth.Token, map[string]string{"ip_address": address}, nil)
	if r.Code != 200 {
		t.Fatalf("apply: %d %s", r.Code, r.Body)
	}
	list := doReq(srv, "GET", path, auth.Token, nil, nil)
	var zone struct {
		Records []struct {
			Type        string `json:"record_type"`
			Name, Value string
		}
	}
	if err := json.Unmarshal(list.Body.Bytes(), &zone); err != nil {
		t.Fatal(err)
	}
	var apex, spf bool
	for _, rr := range zone.Records {
		if rr.Name != "@" {
			continue
		}
		if rr.Type == "A" && rr.Value == address {
			apex = true
		}
		if rr.Type == "TXT" && strings.Contains(rr.Value, "ip4:"+address+" ") {
			spf = true
		}
	}
	if !apex || !spf {
		t.Fatal("missing apex or SPF address")
	}
}
