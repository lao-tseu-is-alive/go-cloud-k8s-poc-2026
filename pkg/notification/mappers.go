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
	CategorySubscription:  goelandv1.NotificationCategory_NOTIFICATION_CATEGORY_SUBSCRIPTION,
}

// subscriptionEvents maps the stored subscription events to their proto enum.
var subscriptionEvents = map[SubscriptionEvent]goelandv1.NotificationSubscriptionEvent{
	EventEntryAdded:        goelandv1.NotificationSubscriptionEvent_NOTIFICATION_SUBSCRIPTION_EVENT_ENTRY_ADDED,
	EventEntryValidated:    goelandv1.NotificationSubscriptionEvent_NOTIFICATION_SUBSCRIPTION_EVENT_ENTRY_VALIDATED,
	EventDocumentAdded:     goelandv1.NotificationSubscriptionEvent_NOTIFICATION_SUBSCRIPTION_EVENT_DOCUMENT_ADDED,
	EventCaseStatus:        goelandv1.NotificationSubscriptionEvent_NOTIFICATION_SUBSCRIPTION_EVENT_CASE_STATUS,
	EventTask:              goelandv1.NotificationSubscriptionEvent_NOTIFICATION_SUBSCRIPTION_EVENT_TASK,
	EventCirculationAnswer: goelandv1.NotificationSubscriptionEvent_NOTIFICATION_SUBSCRIPTION_EVENT_CIRCULATION_ANSWER,
	EventCitizenAnswer:     goelandv1.NotificationSubscriptionEvent_NOTIFICATION_SUBSCRIPTION_EVENT_CITIZEN_ANSWER,
	EventCaseOpened:        goelandv1.NotificationSubscriptionEvent_NOTIFICATION_SUBSCRIPTION_EVENT_CASE_OPENED,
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

// SubscriptionToProto converts a subscription.
func SubscriptionToProto(sub *Subscription) *goelandv1.NotificationSubscription {
	out := &goelandv1.NotificationSubscription{
		Id: sub.ID.String(), CaseBusinessRef: sub.BusinessRef, CaseBusinessRefNamespace: sub.BusinessRefNamespace,
		CaseTitle: sub.CaseTitle, CaseTypeCode: sub.CaseTypeCode, CaseTypeLabel: sub.CaseTypeLabel,
		CreatedAt: timestamppb.New(sub.CreatedAt), UpdatedAt: timestamppb.New(sub.UpdatedAt),
	}
	if sub.CaseID != nil {
		out.CaseId = sub.CaseID.String()
	}
	for _, e := range sub.Events {
		out.Events = append(out.Events, subscriptionEvents[e])
	}
	return out
}

// SubscriptionEventsFromProto converts requested events; an unknown one
// becomes "" and is refused by the service.
func SubscriptionEventsFromProto(events []goelandv1.NotificationSubscriptionEvent) []SubscriptionEvent {
	out := make([]SubscriptionEvent, len(events))
	for i, e := range events {
		for k, v := range subscriptionEvents {
			if v == e {
				out[i] = k
			}
		}
	}
	return out
}

// DigestToProto converts a digest period and its next due time.
func DigestToProto(d Digest) *goelandv1.NotificationDigest {
	return &goelandv1.NotificationDigest{PeriodHours: d.PeriodHours, SendHour: d.SendHour, NextDigestAt: timestamppb.New(d.Next(time.Now()).UTC())}
}
