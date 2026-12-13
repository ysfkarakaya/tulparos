package webmail

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebmailOrigin(t *testing.T) {
	for _, origin := range []string{"", "http://127.0.0.1", "https://mail.example.test/path", "https://a@mail.example.test", "https://mail.example.test/?x=2"} {
		if New(origin, false) != nil {
			t.Errorf("accepted %s", origin)
		}
	}
	if New("https://mail.example.test", true) != nil {
		t.Fatal("external origin in sandbox")
	}
	if New("https://mail.example.test/", false) == nil {
		t.Fatal("valid origin blocked")
	}
}

func TestJMAPClient(t *testing.T) {
	address := "info@example.test"
	secret := rand.Text()
	const msgID = "mail-1"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != address || pass != secret {
			http.Error(w, "", 401)
			return
		}
		if r.Method == "GET" {
			json.NewEncoder(w).Encode(object{"apiUrl": "https://" + r.Host + "/jmap", "primaryAccounts": object{mailCap: "account"}})
			return
		}
		var req struct{ MethodCalls [][]any }
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.MethodCalls) != 1 {
			t.Error("invalid request")
			http.Error(w, "", 400)
			return
		}
		call := req.MethodCalls[0]
		method := call[0].(string)
		args := call[1].(map[string]any)
		if args["accountId"] != "account" {
			t.Error("wrong account")
		}
		var result object
		switch method {
		case "Mailbox/get":
			result = object{"list": []object{{"role": "inbox", "id": "in"}, {"role": "drafts", "id": "d"}, {"role": "sent", "id": "s"}}}
		case "Email/query":
			if args["filter"].(map[string]any)["inMailbox"] != "in" {
				t.Error("wrong folder")
			}
			result = object{"ids": []string{msgID}}
		case "Email/get":
			result = object{"list": []object{{"id": msgID, "textBody": []object{{"partId": "1"}}, "bodyValues": object{"1": object{"value": "Merhaba"}, "2": object{"value": "ignored"}}}}}
		case "Identity/get":
			result = object{"list": []object{{"id": "sender", "email": address}}}
		case "Email/set":
			if args["update"] != nil {
				result = object{"updated": object{msgID: nil}}
			} else {
				draft := args["create"].(map[string]any)["draft"].(map[string]any)
				if draft["from"].([]any)[0].(map[string]any)["email"] != address {
					t.Error("wrong sender")
				}
				result = object{"created": object{"draft": object{"id": "x"}}}
			}
		case "EmailSubmission/set":
			result = object{"notCreated": object{"outgoing": object{"type": "forbidden"}}}
		default:
			t.Errorf("unexpected %s", method)
		}
		json.NewEncoder(w).Encode(object{"methodResponses": [][]any{{method, result, "c"}}})
	}))
	defer server.Close()
	c := New(server.URL, true)
	c.httpClient.Transport = server.Client().Transport
	for _, tc := range []struct {
		in   Input
		want error
	}{
		{Input{Action: "list", Folder: "inbox"}, nil},
		{Input{Action: "read", ID: msgID}, nil},
		{Input{Action: "seen", ID: msgID, Seen: true}, nil},
		{Input{Action: "send", To: "invalid", Body: "test"}, ErrInvalid},
		{Input{Action: "send", To: "test@example.test", Body: "test"}, ErrSubmission},
	} {
		res, err := c.Run(context.Background(), address, secret, tc.in)
		if err != tc.want {
			t.Errorf("%s got %v want %v", tc.in.Action, err, tc.want)
		}
		if tc.in.Action == "read" && res.Text != "Merhaba" {
			t.Fatal("unexpected body")
		}
	}
	if _, err := c.Run(context.Background(), address, rand.Text(), Input{Action: "list"}); err != ErrLogin {
		t.Error("login not rejected")
	}
}
