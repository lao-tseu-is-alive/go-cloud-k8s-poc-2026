package notification

import (
	"html"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

// Message is a rendered notification mail.
type Message struct {
	// To is the recipient's address.
	To string
	// Subject is the subject line.
	Subject string
	// Text is the plain-text body.
	Text string
	// HTML is the HTML body.
	HTML string
}

// messageFacts are what a mail says, read when it is sent.
type messageFacts struct {
	// BusinessRef is the case's business reference.
	BusinessRef string `db:"business_ref"`
	// BusinessRefNamespace is the namespace of that reference.
	BusinessRefNamespace string `db:"business_ref_namespace"`
	// CaseTitle is the case's title.
	CaseTitle string `db:"case_title"`
	// EmailTo is the recipient's current address.
	EmailTo string `db:"email_to"`
	// RecipientName is the recipient's name.
	RecipientName string `db:"recipient_name"`
}

// caseLabel is "<namespace> <ref> — <title>", or the title alone.
func (f messageFacts) caseLabel() string {
	ref := strings.TrimSpace(f.BusinessRefNamespace + " " + f.BusinessRef)
	if f.BusinessRef == "" {
		return f.CaseTitle
	}
	return ref + " — " + f.CaseTitle
}

// Link is the stable address of a case for a recipient: by its business
// reference, which survives a demo reset (GLD-100), the employee's case page
// or the citizen's request page; by its id only when it has no reference.
func Link(publicURL string, citizen bool, caseID uuid.UUID, namespace, ref string) string {
	base := strings.TrimRight(publicURL, "/")
	byRef := namespace != "" && ref != ""
	switch {
	case citizen && byRef:
		return base + "/portail/demandes/ref/" + url.PathEscape(namespace) + "/" + url.PathEscape(ref)
	case citizen:
		return base + "/portail/demandes/" + caseID.String()
	case byRef:
		return base + "/cases/ref/" + url.PathEscape(namespace) + "/" + url.PathEscape(ref)
	default:
		return base + "/cases/" + caseID.String()
	}
}

// render writes the mail of one notification: the kind of notice, the case's
// reference and title and its link, never more of the case.
func render(lang string, category Category, facts messageFacts, link string) Message {
	t := textsFor(lang)
	greeting := t.greeting
	if name := strings.TrimSpace(facts.RecipientName); name != "" {
		greeting += " " + name
	}
	label := facts.caseLabel()
	text := greeting + ",\n\n" + t.sentences[category] + "\n\n" +
		t.caseLabel + " " + label + "\n" + t.linkLabel + " " + link + "\n\n-- \n" + t.footer + "\n"
	esc := html.EscapeString
	body := `<!DOCTYPE html><html><body style="font-family:sans-serif">` +
		"<p>" + esc(greeting) + ",</p><p>" + esc(t.sentences[category]) + "</p>" +
		"<p><strong>" + esc(t.caseLabel) + "</strong> " + esc(label) + "</p>" +
		`<p><a href="` + esc(link) + `">` + esc(t.open) + "</a></p>" +
		`<hr><p style="color:#666;font-size:small">` + esc(t.footer) + "</p></body></html>"
	return Message{To: facts.EmailTo, Subject: t.subjects[category] + " — " + label, Text: text, HTML: body}
}
