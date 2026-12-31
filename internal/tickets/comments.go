package tickets

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/ItzEmoji/onboarding-surwerk/internal/model"
	"github.com/ItzEmoji/onboarding-surwerk/internal/store"
	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

const maxComment = 2000

// CommentOn says where a comment belongs. Exactly one of the numbers is set.
type CommentOn struct{ Ticket, Case string }

// place finds the case and, if there is one, the ticket. Everybody may comment
// on what they can read, also on something that is closed.
func (on CommentOn) place(tx *store.Tx, actor Actor) (c model.Case, ticket model.Ticket, err error) {
	if (on.Ticket == "") == (on.Case == "") {
		return c, ticket, invalidField("ticket", texts.CommentPlace)
	}
	if on.Case != "" {
		c, err = findWholeCase(tx, actor, on.Case)
		return c, ticket, err
	}
	if ticket, err = readableTicket(tx, actor, on.Ticket); err != nil {
		return c, ticket, err
	}
	if ticket.Element == "I_IBAN" && !actor.seesIBAN() { // these comments are hidden from other teams
		return c, ticket, fail(Forbidden, texts.TicketOtherTeam, on.Ticket)
	}
	c, err = tx.Cases.Get(ticket.CaseID)
	return c, ticket, err
}

func commentText(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > maxComment {
		return "", invalidField("text", texts.CommentLength)
	}
	return text, nil
}

// AddComment stores a remark. Its author is always the actor.
func (s *Service) AddComment(ctx context.Context, actor Actor, on CommentOn, text string) (comment model.Comment, err error) {
	if text, err = commentText(text); err != nil {
		return comment, err
	}
	err = s.Store.Update(ctx, func(tx *store.Tx) error {
		c, ticket, err := on.place(tx, actor)
		if err != nil {
			return err
		}
		comment = model.Comment{TicketID: ticket.ID, Author: actor.name, AuthorID: actor.userID(), Text: text, CreatedAt: s.Now()}
		if ticket.ID == 0 {
			comment.CaseID = c.ID
		}
		return tx.Comments.Insert(&comment)
	})
	return comment, err
}

// Comments returns the comments of a ticket or of a case itself.
func (s *Service) Comments(ctx context.Context, actor Actor, on CommentOn) (comments []model.Comment, err error) {
	err = s.Store.View(ctx, func(tx *store.Tx) error {
		c, ticket, err := on.place(tx, actor)
		if err != nil {
			return err
		}
		where := store.Eq{"case_id": c.ID}
		if ticket.ID != 0 {
			where = store.Eq{"ticket_id": ticket.ID}
		}
		comments, err = tx.Comments.Find(where)
		return err
	})
	return comments, err
}

// Wrote reports whether the comment is one of the actor.
func (a Actor) Wrote(comment model.Comment) bool {
	if a.user == nil {
		return a.token != nil && comment.AuthorID == 0 && comment.Author == a.name
	}
	return comment.AuthorID == a.user.ID
}

// EditComment changes the text of an own comment. The history says that it was
// changed, so that nobody can rewrite a discussion unnoticed.
func (s *Service) EditComment(ctx context.Context, actor Actor, id int64, text string) (comment model.Comment, err error) {
	if text, err = commentText(text); err != nil {
		return comment, err
	}
	err = s.onComment(ctx, actor, id, texts.LogCommentEdited, func(tx *store.Tx, found model.Comment) error {
		found.Text, found.EditedAt = text, s.Now()
		comment = found
		return tx.Comments.Update(found)
	})
	return comment, err
}

// DeleteComment removes an own comment.
func (s *Service) DeleteComment(ctx context.Context, actor Actor, id int64) error {
	return s.onComment(ctx, actor, id, texts.LogCommentDeleted, func(tx *store.Tx, _ model.Comment) error { return tx.Comments.Delete(id) })
}

func (s *Service) onComment(ctx context.Context, actor Actor, id int64, log texts.Text, fn func(*store.Tx, model.Comment) error) error {
	return s.Store.Update(ctx, func(tx *store.Tx) error {
		comment, err := tx.Comments.Lock(id)
		if errors.Is(err, store.ErrNotFound) {
			return fail(NotFound, texts.CommentUnknown)
		}
		if err != nil {
			return err
		}
		if visible, err := actor.seesComment(tx, comment); err != nil {
			return err
		} else if !visible {
			return fail(NotFound, texts.CommentUnknown)
		}
		if !actor.Wrote(comment) {
			return fail(Forbidden, texts.CommentNotYours)
		}
		entry := model.LogEntry{At: s.Now(), CaseID: comment.CaseID, Actor: actor.name}
		var number string
		if comment.TicketID != 0 {
			ticket, err := tx.Tickets.Get(comment.TicketID)
			if err != nil {
				return err
			}
			// The element hides the line from teams that may not know about it.
			entry.CaseID, entry.Element, number = ticket.CaseID, ticket.Element, ticket.Number
		} else {
			c, err := tx.Cases.Get(comment.CaseID)
			if err != nil {
				return err
			}
			number = c.Number
		}
		entry.Text = log.With(number).String()
		return errors.Join(fn(tx, comment), tx.Log.Insert(&entry))
	})
}
