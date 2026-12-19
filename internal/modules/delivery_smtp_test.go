package modules

import (
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

func TestQueueSMTPAcceptance(t *testing.T) {
	h, _, d := schedulerFixture(t)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	received := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		wire := textproto.NewConn(conn)
		_ = wire.PrintfLine("220 test.local")
		var recipients []string
		for {
			line, err := wire.ReadLine()
			if err != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "RCPT TO:"):
				recipients = append(recipients, line)
			case line == "DATA":
				_ = wire.PrintfLine("354 continue")
				body, err := wire.ReadDotBytes()
				if err != nil {
					return
				}
				received <- strings.Join(recipients, " ") + string(body)
				_ = wire.PrintfLine("250 accepted")
				return // Drop QUIT on purpose. DATA acceptance is final.
			}
			_ = wire.PrintfLine("250 ok")
		}
	}()
	ctx := t.Context()
	h.SetSandboxMode(false)
	if err = h.SaveSMTPRelay(ctx, SMTPRelayConfig{Enabled: true, Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port}); err != nil {
		t.Fatal(err)
	}
	item, err := h.QueueMIME(ctx, d.ID, "me@example.test", []string{"a@example.test", "b@example.test"}, "test", []byte("Subject: test\r\n\r\ncontent-unique\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err = h.RetryMailQueueItem(ctx, item.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case data := <-received:
		for _, expected := range []string{"a@example.test", "b@example.test", "content-unique"} {
			if !strings.Contains(data, expected) {
				t.Fatal("missing SMTP envelope or body", expected)
			}
		}
	case <-time.After(time.Second):
		t.Fatal("no delivery")
	}
	if h.RetryMailQueueItem(ctx, item.ID) == nil {
		t.Fatal("accepted message submitted twice")
	}
}
