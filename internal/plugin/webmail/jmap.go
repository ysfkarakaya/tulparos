// Package webmail is a small JMAP client. It never provisions accounts or
// stores mail locally. Only the operator can choose the provider origin.
package webmail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"
)

const (
	coreCap = "urn:ietf:params:jmap:core"
	mailCap = "urn:ietf:params:jmap:mail"
	sendCap = "urn:ietf:params:jmap:submission"
)

var (
	ErrLogin       = errors.New("login")
	ErrUnavailable = errors.New("unavailable")
	ErrInvalid     = errors.New("invalid")
	ErrSubmission  = errors.New("submission")
)

type object = map[string]any
type Input struct {
	Action            string
	Folder            string
	Search            string
	Position          int
	ID                string
	Seen              bool
	To, Subject, Body string
}
type Address struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}
type part struct {
	PartID string `json:"partId"`
}
type value struct {
	Value     string `json:"value"`
	Truncated bool   `json:"isTruncated"`
}
type Message struct {
	ID            string           `json:"id"`
	From          []Address        `json:"from"`
	To            []Address        `json:"to"`
	ReplyTo       []Address        `json:"replyTo"`
	Subject       string           `json:"subject"`
	ReceivedAt    string           `json:"receivedAt"`
	Preview       string           `json:"preview"`
	Keywords      map[string]bool  `json:"keywords"`
	HasAttachment bool             `json:"hasAttachment"`
	TextBody      []part           `json:"textBody,omitempty"`
	BodyValues    map[string]value `json:"bodyValues,omitempty"`
	MessageID     []string         `json:"messageId,omitempty"`
}
type Result struct {
	Messages  []Message `json:"messages,omitempty"`
	Text      string    `json:"text,omitempty"`
	Truncated bool      `json:"truncated,omitempty"`
	More      bool      `json:"more,omitempty"`
}
type Client struct {
	origin     string
	httpClient http.Client
}

func New(origin string, sandbox bool) *Client {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(origin), "/"))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return nil
	}
	if sandbox && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return nil
	}
	return &Client{u.String(), http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

type session struct {
	*Client
	address, password, endpoint, account string
}

func (s *session) request(ctx context.Context, endpoint string, payload any, out any) error {
	var body io.Reader
	method := "GET"
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return ErrInvalid
		}
		method = "POST"
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return ErrUnavailable
	}
	req.SetBasicAuth(s.address, s.password)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := s.httpClient.Do(req)
	if err != nil {
		return ErrUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return ErrLogin
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out) != nil {
		return ErrUnavailable
	}
	return nil
}

func (s *session) call(ctx context.Context, method string, args object, output any) error {
	args["accountId"] = s.account
	caps := []string{coreCap, mailCap}
	if strings.HasPrefix(method, "Identity/") || strings.HasPrefix(method, "EmailSubmission/") {
		caps = append(caps, sendCap)
	}
	body := object{"using": caps, "methodCalls": [][]any{{method, args, "c"}}}
	var res struct{ MethodResponses [][]json.RawMessage }
	if err := s.request(ctx, s.endpoint, body, &res); err != nil {
		return err
	}
	if len(res.MethodResponses) == 0 || len(res.MethodResponses[0]) != 3 {
		return ErrUnavailable
	}
	reply := res.MethodResponses[0]
	var name string
	if json.Unmarshal(reply[0], &name) != nil || name != method || json.Unmarshal(reply[1], output) != nil {
		return ErrUnavailable
	}
	return nil
}

func validAddress(raw string) bool {
	a, err := mail.ParseAddress(raw)
	return err == nil && a.Address == raw && !strings.ContainsAny(raw, "\r\n:") && len(raw) <= 254
}
func (c *Client) Run(ctx context.Context, address, password string, in Input) (Result, error) {
	var out Result
	if !validAddress(address) || password == "" || len(password) > 1024 || len(in.Search) > 256 || len(in.ID) > 255 || in.Position < 0 || in.Position > 1000000 {
		return out, ErrInvalid
	}
	s := session{Client: c, address: address, password: password}
	var auth struct {
		APIURL          string
		PrimaryAccounts map[string]string
	}
	if err := s.request(ctx, c.origin+"/.well-known/jmap", nil, &auth); err != nil {
		return out, err
	}
	u, err := url.Parse(auth.APIURL)
	if err != nil || u.Scheme != "https" || "https://"+u.Host != c.origin || u.User != nil || auth.PrimaryAccounts[mailCap] == "" {
		return out, ErrUnavailable
	}
	s.account = auth.PrimaryAccounts[mailCap]
	s.endpoint = auth.APIURL
	if in.Action == "seen" && in.ID != "" {
		var seen any
		if in.Seen {
			seen = true
		}
		var r struct{ Updated map[string]json.RawMessage }
		if err := s.call(ctx, "Email/set", object{"update": object{in.ID: object{"keywords/$seen": seen}}}, &r); err != nil {
			return out, err
		}
		if _, ok := r.Updated[in.ID]; !ok {
			return out, ErrUnavailable
		}
		return out, nil
	}
	if in.Action == "read" && in.ID != "" {
		m, err := s.get(ctx, []string{in.ID}, true)
		if err != nil || len(m) != 1 {
			return out, ErrUnavailable
		}
		for _, p := range m[0].TextBody {
			v := m[0].BodyValues[p.PartID]
			if out.Text != "" {
				out.Text += "\n"
			}
			out.Text += v.Value
			out.Truncated = out.Truncated || v.Truncated
		}
		m[0].BodyValues = nil
		out.Messages = m
		return out, nil
	}
	if in.Action != "list" && in.Action != "send" {
		return out, ErrInvalid
	}
	var boxes struct{ List []struct{ ID, Role string } }
	if err := s.call(ctx, "Mailbox/get", object{"properties": []string{"id", "role"}}, &boxes); err != nil {
		return out, err
	}
	folders := map[string]string{}
	for _, b := range boxes.List {
		folders[b.Role] = b.ID
	}
	if in.Action == "send" {
		return out, s.send(ctx, folders, in)
	}
	if in.Folder != "sent" && in.Folder != "inbox" {
		return out, ErrInvalid
	}
	if folders[in.Folder] == "" {
		return out, ErrUnavailable
	}
	filter := object{"inMailbox": folders[in.Folder]}
	if strings.TrimSpace(in.Search) != "" {
		filter["text"] = strings.TrimSpace(in.Search)
	}
	var page struct{ IDs []string }
	err = s.call(ctx, "Email/query", object{"filter": filter, "sort": []object{{"property": "receivedAt", "isAscending": false}}, "position": in.Position, "limit": 26}, &page)
	if err != nil || len(page.IDs) == 0 {
		return out, err
	}
	if len(page.IDs) > 25 {
		out.More = true
		page.IDs = page.IDs[:25]
	}
	out.Messages, err = s.get(ctx, page.IDs, false)
	return out, err
}

func (s *session) get(ctx context.Context, ids []string, full bool) ([]Message, error) {
	props := []string{"id", "from", "to", "replyTo", "subject", "receivedAt", "preview", "keywords", "hasAttachment", "messageId"}
	args := object{"ids": ids}
	if full {
		props = append(props, "textBody", "bodyValues")
		args["fetchTextBodyValues"] = true
		args["maxBodyValueBytes"] = 256 << 10
	}
	args["properties"] = props
	var r struct{ List []Message }
	err := s.call(ctx, "Email/get", args, &r)
	return r.List, err
}

func (s *session) send(ctx context.Context, folders map[string]string, in Input) error {
	if !validAddress(in.To) || strings.ContainsAny(in.Subject, "\r\n") || len(in.Subject) > 512 || len(in.Body) > 128<<10 || strings.TrimSpace(in.Body) == "" {
		return ErrInvalid
	}
	if folders["drafts"] == "" || folders["sent"] == "" {
		return ErrUnavailable
	}
	var identities struct{ List []struct{ ID, Email string } }
	if err := s.call(ctx, "Identity/get", object{}, &identities); err != nil {
		return err
	}
	identity := ""
	for _, i := range identities.List {
		if strings.EqualFold(i.Email, s.address) {
			identity = i.ID
			break
		}
	}
	if identity == "" {
		return ErrUnavailable
	}
	msg := object{"mailboxIds": object{folders["drafts"]: true}, "keywords": object{"$draft": true, "$seen": true},
		"from": []object{{"email": s.address}}, "to": []object{{"email": in.To}}, "subject": in.Subject,
		"bodyStructure": object{"type": "text/plain", "partId": "text"}, "bodyValues": object{"text": object{"value": in.Body}}}
	if in.ID != "" {
		orig, err := s.get(ctx, []string{in.ID}, false)
		if err != nil || len(orig) != 1 {
			return ErrUnavailable
		}
		if len(orig[0].MessageID) > 0 {
			msg["inReplyTo"] = orig[0].MessageID
		}
	}
	var draft, submitted struct {
		Created map[string]struct{ ID string }
	}
	if err := s.call(ctx, "Email/set", object{"create": object{"draft": msg}}, &draft); err != nil {
		return err
	}
	id := draft.Created["draft"].ID
	if id == "" {
		return ErrUnavailable
	}
	submit := object{"create": object{"outgoing": object{"identityId": identity, "emailId": id}},
		"onSuccessUpdateEmail": object{"#outgoing": object{"mailboxIds/" + folders["drafts"]: nil, "mailboxIds/" + folders["sent"]: true, "keywords/$draft": nil}}}
	if err := s.call(ctx, "EmailSubmission/set", submit, &submitted); err != nil || submitted.Created["outgoing"].ID == "" {
		return ErrSubmission
	}
	return nil
}
