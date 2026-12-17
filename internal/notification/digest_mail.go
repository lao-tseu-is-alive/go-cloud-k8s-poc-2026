package notification

import (
	"context"
	"fmt"
	"html"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

const (
	// SubscriptionsPath is the SPA page where a person manages its
	// subscriptions and digest, linked from every digest.
	SubscriptionsPath = "/subscriptions"
	// digestMaxLines is the most events a digest lists; the rest are counted.
	digestMaxLines = 50
)

// digestLine is one event of a digest.
type digestLine struct {
	// CaseID is the case concerned.
	CaseID uuid.UUID `db:"case_id"`
	// EventType is the audit event (TIMELINE_ENTRY_ADDED...).
	EventType string `db:"event_type"`
	// BusinessRef is the case's business reference.
	BusinessRef string `db:"business_ref"`
	// BusinessRefNamespace is the namespace of that reference.
	BusinessRefNamespace string `db:"business_ref_namespace"`
	// CaseTitle is the case's title.
	CaseTitle string `db:"case_title"`
}

// facts are the case facts of a line, for its label.
func (l digestLine) facts() messageFacts {
	return messageFacts{BusinessRef: l.BusinessRef, BusinessRefNamespace: l.BusinessRefNamespace, CaseTitle: l.CaseTitle}
}

// recipientFacts are an employee's address and name.
type recipientFacts struct {
	// EmailTo is the current address.
	EmailTo string `db:"email_to"`
	// RecipientName is the name.
	RecipientName string `db:"recipient_name"`
}

// sendDigest mails one person's due digest notifications in one message and
// records the outcome on all of them. A case the person may no longer read
// (an access withdrawn while the digest waited) is left out, its rows skipped.
func (s *Sender) sendDigest(ctx context.Context, batch []claimed) (outcome, error) {
	recipientID := batch[0].RecipientID
	batch, err := s.readableOnly(ctx, batch)
	if err != nil || len(batch) == 0 {
		return outcomeSkipped, err
	}
	ids := make([]uuid.UUID, len(batch))
	for i, n := range batch {
		ids[i] = n.ID
	}
	rows, err := s.pool.Query(ctx, recipientSQL, pgx.NamedArgs{"recipient_id": recipientID})
	if err != nil {
		return outcomeFailed, fmt.Errorf("digest of %s: read recipient: %w", recipientID, err)
	}
	who, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByName[recipientFacts])
	if err != nil {
		return outcomeFailed, fmt.Errorf("digest of %s: read recipient: %w", recipientID, err)
	}
	rows, err = s.pool.Query(ctx, digestLinesSQL, pgx.NamedArgs{"ids": ids})
	if err != nil {
		return outcomeFailed, fmt.Errorf("digest of %s: read lines: %w", recipientID, err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowToStructByName[digestLine])
	if err != nil {
		return outcomeFailed, fmt.Errorf("digest of %s: read lines: %w", recipientID, err)
	}
	return s.deliver(ctx, batch, who.EmailTo, func() Message { return renderDigest(s.cfg.Lang, s.cfg.PublicURL, who, lines) })
}

// readableOnly keeps the notifications of the cases their recipient may
// still READ and marks the others skipped.
func (s *Sender) readableOnly(ctx context.Context, batch []claimed) ([]claimed, error) {
	readable := map[uuid.UUID]bool{}
	var kept []claimed
	var dropped []uuid.UUID
	for _, n := range batch {
		ok, seen := readable[n.CaseID]
		if !seen {
			access, err := rights.EffectiveAccessTx(ctx, s.pool, n.RecipientID, n.CaseID)
			if err != nil {
				return nil, fmt.Errorf("digest of %s: access to %s: %w", n.RecipientID, n.CaseID, err)
			}
			ok = access.Level >= rights.LevelRead
			readable[n.CaseID] = ok
		}
		if ok {
			kept = append(kept, n)
		} else {
			dropped = append(dropped, n.ID)
		}
	}
	if len(dropped) > 0 {
		if _, err := s.pool.Exec(ctx, markSkippedSQL, pgx.NamedArgs{"ids": dropped}); err != nil {
			return nil, err
		}
	}
	return kept, nil
}

// renderDigest writes the mail of a digest: the events grouped by case, each
// case with its reference, title and stable link, never more of the case; at
// most digestMaxLines events, the rest counted.
func renderDigest(lang, publicURL string, who recipientFacts, lines []digestLine) Message {
	t := textsFor(lang)
	greeting := t.greeting
	if name := strings.TrimSpace(who.RecipientName); name != "" {
		greeting += " " + name
	}
	shown, more := lines, 0
	if len(lines) > digestMaxLines {
		shown, more = lines[:digestMaxLines], len(lines)-digestMaxLines
	}
	manage := strings.TrimRight(publicURL, "/") + SubscriptionsPath
	esc := html.EscapeString
	var text, body strings.Builder
	text.WriteString(greeting + ",\n\n" + t.digestIntro + "\n")
	body.WriteString(`<!DOCTYPE html><html><body style="font-family:sans-serif"><p>` + esc(greeting) + ",</p><p>" + esc(t.digestIntro) + "</p>")
	for i, l := range shown {
		if i == 0 || l.CaseID != shown[i-1].CaseID {
			closeList(&body, i > 0)
			link := Link(publicURL, false, l.CaseID, l.BusinessRefNamespace, l.BusinessRef)
			text.WriteString("\n" + l.facts().caseLabel() + "\n" + link + "\n")
			body.WriteString(`<p><strong><a href="` + esc(link) + `">` + esc(l.facts().caseLabel()) + "</a></strong></p><ul>")
		}
		text.WriteString("  - " + t.eventLabel(l.EventType) + "\n")
		body.WriteString("<li>" + esc(t.eventLabel(l.EventType)) + "</li>")
	}
	closeList(&body, len(shown) > 0)
	if more > 0 {
		text.WriteString("\n" + fmt.Sprintf(t.digestMore, more) + "\n")
		body.WriteString("<p>" + esc(fmt.Sprintf(t.digestMore, more)) + "</p>")
	}
	text.WriteString("\n" + t.manage + " " + manage + "\n\n-- \n" + t.footer + "\n")
	body.WriteString(`<p><a href="` + esc(manage) + `">` + esc(t.manage) + `</a></p><hr><p style="color:#666;font-size:small">` +
		esc(t.footer) + "</p></body></html>")
	return Message{To: who.EmailTo, Subject: digestSubject(t, lines), Text: text.String(), HTML: body.String()}
}

// closeList ends a case's list of events in the HTML body.
func closeList(body *strings.Builder, open bool) {
	if open {
		body.WriteString("</ul>")
	}
}

// digestSubject names the single event and its case, or counts the events.
func digestSubject(t texts, lines []digestLine) string {
	if len(lines) == 1 {
		return t.eventLabel(lines[0].EventType) + " — " + lines[0].facts().caseLabel()
	}
	return fmt.Sprintf(t.digestSubject, len(lines))
}
