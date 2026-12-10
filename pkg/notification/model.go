package notification

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// Category is why a person is notified; preferences are per category.
type Category string

const (
	// CategoryTaskMine is a task given to the person.
	CategoryTaskMine Category = "TASK_MINE"
	// CategoryTaskUnit is a task given to a unit the person dispatches.
	CategoryTaskUnit Category = "TASK_UNIT"
	// CategoryCitizenAnswer is a citizen's answer on a case the person works on.
	CategoryCitizenAnswer Category = "CITIZEN_ANSWER"
	// CategoryShare is, for a citizen, an element shared with it.
	CategoryShare Category = "SHARE"
	// CategoryFiled is, for a citizen, the acknowledgement of its filing.
	CategoryFiled Category = "FILED"
)

// StaffCategories are the categories of an employee, in display order.
var StaffCategories = []Category{CategoryTaskMine, CategoryTaskUnit, CategoryCitizenAnswer, CategorySubscription}

// CitizenCategories are the categories of a citizen, in display order.
var CitizenCategories = []Category{CategoryShare, CategoryFiled}

// EmailStatus is what became of a notification's e-mail.
type EmailStatus string

const (
	// EmailPending is waiting to be sent, or to be retried.
	EmailPending EmailStatus = "PENDING"
	// EmailSent was accepted by the SMTP relay.
	EmailSent EmailStatus = "SENT"
	// EmailSkipped is not mailed: no address, the category off, no relay, or
	// a digest's case the person may no longer read.
	EmailSkipped EmailStatus = "SKIPPED"
	// EmailFailed was given up after the last attempt.
	EmailFailed EmailStatus = "FAILED"
)

// CitizenPrefix starts the recipient id of a citizen: "portal:<actor id>",
// the operator id the portal writes (portal.OperatorPrefix).
const CitizenPrefix = "portal:"

// CitizenRecipient is the recipient id of the citizen of an actor.
func CitizenRecipient(actorID uuid.UUID) string { return CitizenPrefix + actorID.String() }

// citizenActor returns the actor of a citizen's recipient id.
func citizenActor(recipientID string) (uuid.UUID, bool) {
	rest, ok := strings.CutPrefix(recipientID, CitizenPrefix)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(rest)
	return id, err == nil
}

// Notification is one notice to one person.
type Notification struct {
	// ID is the notification UUID.
	ID uuid.UUID `db:"id"`
	// RecipientID is the user id, or CitizenPrefix and the actor id.
	RecipientID string `db:"recipient_id"`
	// Category is why the person is notified.
	Category Category `db:"category"`
	// EventType is the audit event behind it.
	EventType string `db:"event_type"`
	// CaseID is the case concerned.
	CaseID uuid.UUID `db:"case_id"`
	// BusinessRef is the case's business reference; empty when it has none.
	BusinessRef string `db:"business_ref"`
	// BusinessRefNamespace is the namespace of that reference.
	BusinessRefNamespace string `db:"business_ref_namespace"`
	// CaseTitle is the case's current title.
	CaseTitle string `db:"case_title"`
	// CreatedAt is when the notification was written.
	CreatedAt time.Time `db:"created_at"`
	// ReadAt is when the person marked it read; nil while unread.
	ReadAt *time.Time `db:"read_at"`
	// EmailStatus is what became of its e-mail.
	EmailStatus EmailStatus `db:"email_status"`
	// EmailTo is the address the e-mail was sent or tried to.
	EmailTo string `db:"email_to"`
	// Attempts counts the sending attempts.
	Attempts int32 `db:"attempts"`
	// LastError is the last sending error.
	LastError string `db:"last_error"`
}

// Preference is a person's choice for one category.
type Preference struct {
	// Category is the category.
	Category Category `db:"category"`
	// Email reports whether its notifications are also mailed.
	Email bool `db:"email"`
}

// Page is a page of notifications.
type Page struct {
	// Notifications are the page, newest first.
	Notifications []*Notification
	// NextPageToken fetches the next page; empty on the last page.
	NextPageToken string
	// Unread counts the person's unread notifications on the cases the list keeps
	// (READ for an employee, its own requests for a citizen).
	Unread int32
}

// Backlog is the state of the mail queue, for the metrics (GLD-112).
type Backlog struct {
	// Pending counts the mails to send, due or waiting for a retry.
	Pending int64 `db:"pending"`
	// Failed counts the mails given up, kept until the retention purges them.
	Failed int64 `db:"failed"`
	// OldestDueAt is the earliest next attempt already due; nil when none.
	OldestDueAt *time.Time `db:"oldest_due_at"`
}
