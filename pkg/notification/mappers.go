package notification

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
)

// categories maps the stored categories to their proto enum.
var categories = map[Category]goelandv1.NotificationCategory{
	CategoryTaskMine:      goelandv1.NotificationCategory_NOTIFICATION_CATEGORY_TASK_MINE,
	CategoryTaskUnit:      goelandv1.NotificationCategory_NOTIFICATION_CATEGORY_TASK_UNIT,
	CategoryCitizenAnswer: goelandv1.NotificationCategory_NOTIFICATION_CATEGORY_CITIZEN_ANSWER,
	CategoryShare:         goelandv1.NotificationCategory_NOTIFICATION_CATEGORY_SHARE,
	CategoryFiled:         goelandv1.NotificationCategory_NOTIFICATION_CATEGORY_FILED,
}

// emailStatuses maps the stored e-mail statuses to their proto enum.
var emailStatuses = map[EmailStatus]goelandv1.NotificationEmailStatus{
	EmailPending: goelandv1.NotificationEmailStatus_NOTIFICATION_EMAIL_STATUS_PENDING,
	EmailSent:    goelandv1.NotificationEmailStatus_NOTIFICATION_EMAIL_STATUS_SENT,
	EmailSkipped: goelandv1.NotificationEmailStatus_NOTIFICATION_EMAIL_STATUS_SKIPPED,
	EmailFailed:  goelandv1.NotificationEmailStatus_NOTIFICATION_EMAIL_STATUS_FAILED,
}

// CategoryFromProto returns the category of a proto enum; "" when unknown.
func CategoryFromProto(c goelandv1.NotificationCategory) Category {
	for k, v := range categories {
		if v == c {
			return k
		}
	}
	return ""
}

// ToProto converts a notification.
func ToProto(n *Notification) *goelandv1.Notification {
	out := &goelandv1.Notification{
		Id: n.ID.String(), Category: categories[n.Category], EventType: n.EventType, CaseId: n.CaseID.String(),
		CaseBusinessRef: n.BusinessRef, CaseBusinessRefNamespace: n.BusinessRefNamespace, CaseTitle: n.CaseTitle,
		CreatedAt: timestamppb.New(n.CreatedAt), EmailStatus: emailStatuses[n.EmailStatus],
	}
	if n.ReadAt != nil {
		out.ReadAt = timestamppb.New(n.ReadAt.In(time.UTC))
	}
	return out
}

// ListToProto converts a list of notifications.
func ListToProto(list []*Notification) []*goelandv1.Notification {
	out := make([]*goelandv1.Notification, len(list))
	for i, n := range list {
		out[i] = ToProto(n)
	}
	return out
}

// DeliveryToProto converts a notification seen by an administrator.
func DeliveryToProto(n *Notification) *goelandv1.NotificationDelivery {
	return &goelandv1.NotificationDelivery{
		Notification: ToProto(n), RecipientId: n.RecipientID, EmailTo: n.EmailTo, Attempts: n.Attempts, LastError: n.LastError,
	}
}

// PreferencesToProto converts preferences.
func PreferencesToProto(prefs []Preference) []*goelandv1.NotificationPreference {
	out := make([]*goelandv1.NotificationPreference, len(prefs))
	for i, p := range prefs {
		out[i] = &goelandv1.NotificationPreference{Category: categories[p.Category], Email: p.Email}
	}
	return out
}

// PreferencesFromProto converts requested preferences; an unknown category
// becomes "" and is refused by the service.
func PreferencesFromProto(prefs []*goelandv1.NotificationPreference) []Preference {
	out := make([]Preference, len(prefs))
	for i, p := range prefs {
		out[i] = Preference{Category: CategoryFromProto(p.GetCategory()), Email: p.GetEmail()}
	}
	return out
}
