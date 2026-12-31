// Package notify sends the internal messages of the outbox by email.
package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/secret"
	"github.com/ItzEmoji/onboarding-surwerk/internal/settings"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

const (
	timeout     = 15 * time.Second
	maxAttempts = 3
	retryAfter  = time.Minute
)

// Service sends messages.
type Service struct {
	Store   store.Store
	Secrets *secret.Box
	Now     func() time.Time
}

// SendDue sends the waiting messages. After three failures a message stays in
// the outbox as failed.
func (s *Service) SendDue(ctx context.Context) error {
	var values settings.Values
	var messages []model.Message
	err := s.Store.View(ctx, func(tx *store.Tx) (err error) {
		if values, err = settings.Load(tx); err != nil || !values.Bool(settings.SMTPEnabled) {
			return err
		}
		messages, err = tx.Messages.Find(store.Eq{"status": model.MessageQueued})
		return err
	})
	if err != nil {
		return err
	}
	for _, message := range messages {
		if s.Now().Before(message.CreatedAt.Add(time.Duration(message.Attempts) * retryAfter)) {
			continue
		}
		sendErr := s.Send(ctx, values, message)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		message.Attempts++
		message.Error = ""
		switch {
		case sendErr == nil:
			message.Status, message.SentAt = model.MessageSent, s.Now()
		case message.Attempts >= maxAttempts:
			message.Status, message.Error = model.MessageFailed, texts.Say(texts.Current(), sendErr)
		default:
			message.Error = texts.Say(texts.Current(), sendErr)
		}
		if err := s.Store.Update(ctx, func(tx *store.Tx) error { return tx.Messages.Update(message) }); err != nil {
			return err
		}
	}
	return nil
}

// Send delivers one message with the given settings.
func (s *Service) Send(ctx context.Context, values settings.Values, message model.Message) (err error) {
	recipients := append(append([]string{}, message.To...), message.Cc...)
	if len(recipients) == 0 {
		return texts.NewError(texts.NoRecipientAddress)
	}
	sender, err := mail.ParseAddress(values[settings.SMTPSender])
	if err != nil {
		return texts.Errorf(texts.SenderProblem, err)
	}
	password := ""
	if stored := values[settings.SMTPPassword]; stored != "" {
		if password, err = s.Secrets.Decrypt(stored); err != nil {
			return err
		}
	}
	host := values[settings.SMTPHost]
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	connection, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(host, values[settings.SMTPPort]))
	if err != nil {
		return texts.Errorf(texts.SMTPOffline, err)
	}
	deadline, _ := ctx.Deadline()
	if err := connection.SetDeadline(deadline); err != nil {
		return errors.Join(err, connection.Close())
	}
	client, err := smtp.NewClient(connection, host)
	if err != nil {
		return errors.Join(err, connection.Close())
	}
	defer func() { _ = client.Close() }() // after Quit the connection is already closed
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("STARTTLS: %w", err)
		}
	}
	if user := values[settings.SMTPUser]; user != "" {
		// PlainAuth refuses to send the password over an unencrypted connection.
		if err := client.Auth(smtp.PlainAuth("", user, password, host)); err != nil {
			return texts.Errorf(texts.SMTPLoginProblem, err)
		}
	}
	if err := client.Mail(sender.Address); err != nil {
		return err
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return texts.Errorf(texts.RecipientProblem, recipient, err)
		}
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write(compose(sender, message, s.Now())); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// compose builds the text of the email. Base64 keeps umlauts and long lines
// intact, and the encoded subject cannot smuggle in another header.
func compose(sender *mail.Address, message model.Message, now time.Time) []byte {
	var text bytes.Buffer
	header := func(name, value string) { fmt.Fprintf(&text, "%s: %s\r\n", name, value) }
	header("From", sender.String())
	header("To", strings.Join(message.To, ", "))
	if len(message.Cc) > 0 {
		header("Cc", strings.Join(message.Cc, ", "))
	}
	header("Subject", mime.QEncoding.Encode("utf-8", strings.Join(strings.Fields(message.Subject), " ")))
	header("Date", now.Format(time.RFC1123Z))
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "base64")
	text.WriteString("\r\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(message.Body))
	for len(encoded) > 76 {
		text.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	text.WriteString(encoded + "\r\n")
	return text.Bytes()
}
