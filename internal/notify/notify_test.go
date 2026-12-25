package notify

import (
	"bufio"
	"context"
	"encoding/base64"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
)

// mailServer accepts one email and returns everything the client sent.
func mailServer(t *testing.T) (port string, received <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	result := make(chan string, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return // the test closed the listener
		}
		defer func() { _ = connection.Close() }()
		var log strings.Builder
		defer func() { result <- log.String() }()
		reply := func(line string) { _, _ = connection.Write([]byte(line + "\r\n")) }
		reply("220 test")
		inData := false
		for scanner := bufio.NewScanner(connection); scanner.Scan(); {
			line := scanner.Text()
			log.WriteString(line + "\n")
			switch {
			case inData && line == ".":
				inData = false
				reply("250 ok")
			case inData:
			case line == "DATA":
				inData = true
				reply("354 go")
			case line == "QUIT":
				reply("221 bye")
				return
			default:
				reply("250 ok")
			}
		}
	}()
	_, port, _ = net.SplitHostPort(listener.Addr().String())
	return port, result
}

func setup(t *testing.T, port string, message model.Message) (*Service, *time.Time, func() model.Message) {
	t.Helper()
	now := time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)
	box, err := secret.NewBox(secret.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Store: store.NewMemory(), Secrets: box, Now: func() time.Time { return now }}
	message.Status, message.CreatedAt = model.MessageQueued, now
	err = s.Store.Update(context.Background(), func(tx *store.Tx) error {
		for key, value := range map[string]string{settings.SMTPEnabled: "true", settings.SMTPHost: "127.0.0.1", settings.SMTPPort: port} {
			if err := tx.Settings.Insert(&model.Setting{Key: key, Value: value}); err != nil {
				return err
			}
		}
		return tx.Messages.Insert(&message)
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, &now, func() (stored model.Message) {
		err := s.Store.View(context.Background(), func(tx *store.Tx) (err error) {
			stored, err = tx.Messages.Get(message.ID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return stored
	}
}

func TestSendDue_DeliversMessage(t *testing.T) {
	port, received := mailServer(t)
	body := "Grüezi\n" + strings.Repeat("Zürich ", 30)
	s, _, stored := setup(t, port, model.Message{To: []string{"hans.meier@surrwerk.local"}, Cc: []string{"hr@surrwerk.local"},
		Subject: "Erinnerung für Jürg\r\nBcc: fremd@example.com", Body: body})
	if err := s.SendDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if message := stored(); message.Status != model.MessageSent || message.SentAt.IsZero() {
		t.Fatalf("status %q, error %q", message.Status, message.Error)
	}
	mail := <-received
	for _, want := range []string{"RCPT TO:<hans.meier@surrwerk.local>", "RCPT TO:<hr@surrwerk.local>", "Cc: hr@surrwerk.local"} {
		if !strings.Contains(mail, want) {
			t.Errorf("the email lacks %q:\n%s", want, mail)
		}
	}
	if strings.Contains(mail, "\nBcc:") {
		t.Error("the subject added a header")
	}
	_, text, _ := strings.Cut(mail, "\n\n")
	text, _, _ = strings.Cut(text, "\n.\n")
	if decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(text, "\n", "")); err != nil || string(decoded) != body {
		t.Errorf("the body changed: %q, %v", decoded, err)
	}
}

func TestSendDue_GivesUpAfterThreeAttempts(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	if err := listener.Close(); err != nil { // nobody listens on this port now
		t.Fatal(err)
	}
	s, now, stored := setup(t, port, model.Message{To: []string{"hans.meier@surrwerk.local"}, Subject: "Test"})
	send := func() {
		t.Helper()
		if err := s.SendDue(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	send()
	send() // too early, must not count
	if message := stored(); message.Attempts != 1 || message.Status != model.MessageQueued || message.Error == "" {
		t.Fatalf("after the first failure: %+v", message)
	}
	for range 2 {
		*now = now.Add(5 * time.Minute)
		send()
	}
	if message := stored(); message.Attempts != maxAttempts || message.Status != model.MessageFailed {
		t.Fatalf("after three failures: %+v", message)
	}
}

func TestSendDue_NeedsRecipient(t *testing.T) {
	s, _, stored := setup(t, "25", model.Message{Subject: "Test"})
	if err := s.SendDue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if message := stored(); !strings.Contains(message.Error, "Empfänger") {
		t.Errorf("error %q", message.Error)
	}
}
