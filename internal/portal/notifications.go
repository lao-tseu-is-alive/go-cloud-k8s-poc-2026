package portal

import (
	"context"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/notification"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
)

// The citizen's notifications (GLD-102): its own rows only, on the requests it
// is still the requester of, read through the notification service with the
// citizen's recipient id; never an employee RPC with a filter.

// citizenReader resolves the caller as a citizen and names its notifications.
func (s *ConnectServer) citizenReader(ctx context.Context) (notification.Reader, error) {
	c, err := s.Citizen(ctx)
	if err != nil {
		return notification.Reader{}, err
	}
	return notification.Reader{RecipientID: notification.CitizenRecipient(c.ActorID)}, nil
}

// ListMyPortalNotifications pages the citizen's notifications.
func (s *ConnectServer) ListMyPortalNotifications(ctx context.Context, req *connect.Request[goelandv1.ListMyPortalNotificationsRequest]) (*connect.Response[goelandv1.ListMyPortalNotificationsResponse], error) {
	r, err := s.citizenReader(ctx)
	if err != nil {
		return nil, err
	}
	page, err := s.notes.ListMine(ctx, r, int(req.Msg.PageSize), req.Msg.PageToken, req.Msg.UnreadOnly)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.ListMyPortalNotificationsResponse{
		Notifications: notification.ListToProto(page.Notifications), NextPageToken: page.NextPageToken, UnreadCount: page.Unread,
	}), nil
}

// MarkMyPortalNotificationsRead marks the citizen's notifications read.
func (s *ConnectServer) MarkMyPortalNotificationsRead(ctx context.Context, req *connect.Request[goelandv1.MarkMyPortalNotificationsReadRequest]) (*connect.Response[goelandv1.MarkMyPortalNotificationsReadResponse], error) {
	r, err := s.citizenReader(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(req.Msg.Ids))
	for _, raw := range req.Msg.Ids {
		id, err := rpckit.ParseUUID(raw)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	unread, err := s.notes.MarkRead(ctx, r, ids, req.Msg.All)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.MarkMyPortalNotificationsReadResponse{UnreadCount: unread}), nil
}

// GetMyPortalNotificationPreferences returns the citizen's preferences.
func (s *ConnectServer) GetMyPortalNotificationPreferences(ctx context.Context, _ *connect.Request[goelandv1.GetMyPortalNotificationPreferencesRequest]) (*connect.Response[goelandv1.GetMyPortalNotificationPreferencesResponse], error) {
	r, err := s.citizenReader(ctx)
	if err != nil {
		return nil, err
	}
	prefs, err := s.notes.Preferences(ctx, r.RecipientID, notification.CitizenCategories)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.GetMyPortalNotificationPreferencesResponse{Preferences: notification.PreferencesToProto(prefs)}), nil
}

// UpdateMyPortalNotificationPreferences records the citizen's preferences.
func (s *ConnectServer) UpdateMyPortalNotificationPreferences(ctx context.Context, req *connect.Request[goelandv1.UpdateMyPortalNotificationPreferencesRequest]) (*connect.Response[goelandv1.UpdateMyPortalNotificationPreferencesResponse], error) {
	r, err := s.citizenReader(ctx)
	if err != nil {
		return nil, err
	}
	prefs, err := s.notes.UpdatePreferences(ctx, r.RecipientID, notification.CitizenCategories, notification.PreferencesFromProto(req.Msg.Preferences))
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.UpdateMyPortalNotificationPreferencesResponse{Preferences: notification.PreferencesToProto(prefs)}), nil
}
