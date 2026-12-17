package notification

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	goelandv1 "github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/gen/goeland/v1/goelandv1connect"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/rpckit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// ConnectServer exposes Service through the generated NotificationService contract.
type ConnectServer struct {
	service *Service
	authz   *rights.Authorizer
	log     *slog.Logger
	goelandv1connect.UnimplementedNotificationServiceHandler
}

// NewConnectServer builds a NotificationService ConnectServer; authz resolves
// the reader's READ filter. A nil logger falls back to slog.Default.
func NewConnectServer(service *Service, authz *rights.Authorizer, log *slog.Logger) (*ConnectServer, error) {
	if service == nil {
		return nil, errors.New("notification service is required")
	}
	if authz == nil {
		return nil, errors.New("notification connect server: an authorizer is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &ConnectServer{service: service, authz: authz, log: log}, nil
}

// mapError converts domain errors to Connect status codes, logging unexpected ones.
func (s *ConnectServer) mapError(err error) *connect.Error {
	return rpckit.ToConnectError(s.log, "notification", err)
}

// reader authenticates an employee and resolves its READ filter.
func (s *ConnectServer) reader(ctx context.Context) (Reader, error) {
	viewer, err := s.authz.Reader(ctx)
	if err != nil {
		return Reader{}, err
	}
	return Reader{RecipientID: viewer.UserID, Viewer: &viewer}, nil
}

// ListMyNotifications pages the caller's notifications.
func (s *ConnectServer) ListMyNotifications(ctx context.Context, req *connect.Request[goelandv1.ListMyNotificationsRequest]) (*connect.Response[goelandv1.ListMyNotificationsResponse], error) {
	r, err := s.reader(ctx)
	if err != nil {
		return nil, err
	}
	page, err := s.service.ListMine(ctx, r, int(req.Msg.PageSize), req.Msg.PageToken, req.Msg.UnreadOnly)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.ListMyNotificationsResponse{
		Notifications: ListToProto(page.Notifications), NextPageToken: page.NextPageToken, UnreadCount: page.Unread,
	}), nil
}

// MarkNotificationsRead marks the caller's notifications read.
func (s *ConnectServer) MarkNotificationsRead(ctx context.Context, req *connect.Request[goelandv1.MarkNotificationsReadRequest]) (*connect.Response[goelandv1.MarkNotificationsReadResponse], error) {
	r, err := s.reader(ctx)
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
	unread, err := s.service.MarkRead(ctx, r, ids, req.Msg.All)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.MarkNotificationsReadResponse{UnreadCount: unread}), nil
}

// GetMyNotificationPreferences returns the caller's preferences.
func (s *ConnectServer) GetMyNotificationPreferences(ctx context.Context, _ *connect.Request[goelandv1.GetMyNotificationPreferencesRequest]) (*connect.Response[goelandv1.GetMyNotificationPreferencesResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeRead)
	if err != nil {
		return nil, err
	}
	prefs, err := s.service.Preferences(ctx, rights.OperatorID(user), StaffCategories)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.GetMyNotificationPreferencesResponse{Preferences: PreferencesToProto(prefs)}), nil
}

// UpdateMyNotificationPreferences records the caller's preferences.
func (s *ConnectServer) UpdateMyNotificationPreferences(ctx context.Context, req *connect.Request[goelandv1.UpdateMyNotificationPreferencesRequest]) (*connect.Response[goelandv1.UpdateMyNotificationPreferencesResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeRead)
	if err != nil {
		return nil, err
	}
	prefs, err := s.service.UpdatePreferences(ctx, rights.OperatorID(user), StaffCategories, PreferencesFromProto(req.Msg.Preferences))
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.UpdateMyNotificationPreferencesResponse{Preferences: PreferencesToProto(prefs)}), nil
}

// ListMyNotificationSubscriptions returns the caller's subscriptions and digest.
func (s *ConnectServer) ListMyNotificationSubscriptions(ctx context.Context, req *connect.Request[goelandv1.ListMyNotificationSubscriptionsRequest]) (*connect.Response[goelandv1.ListMyNotificationSubscriptionsResponse], error) {
	r, err := s.reader(ctx)
	if err != nil {
		return nil, err
	}
	var caseID *uuid.UUID
	if req.Msg.CaseId != "" {
		id, err := rpckit.ParseUUID(req.Msg.CaseId)
		if err != nil {
			return nil, err
		}
		caseID = &id
	}
	list, digest, err := s.service.Subscriptions(ctx, *r.Viewer, caseID)
	if err != nil {
		return nil, s.mapError(err)
	}
	out := make([]*goelandv1.NotificationSubscription, len(list))
	for i, sub := range list {
		out[i] = SubscriptionToProto(sub)
	}
	return connect.NewResponse(&goelandv1.ListMyNotificationSubscriptionsResponse{Subscriptions: out, Digest: DigestToProto(digest)}), nil
}

// SetMyNotificationSubscription subscribes the caller, for itself only.
func (s *ConnectServer) SetMyNotificationSubscription(ctx context.Context, req *connect.Request[goelandv1.SetMyNotificationSubscriptionRequest]) (*connect.Response[goelandv1.SetMyNotificationSubscriptionResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeRead)
	if err != nil {
		return nil, err
	}
	in := SubscriptionInput{CaseTypeCode: req.Msg.GetCaseTypeCode(), Events: SubscriptionEventsFromProto(req.Msg.Events)}
	if raw := req.Msg.GetCaseId(); raw != "" {
		id, err := rpckit.ParseUUID(raw)
		if err != nil {
			return nil, err
		}
		in.CaseID = &id
	}
	sub, err := s.service.Subscribe(ctx, rights.OperatorID(user), in)
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.SetMyNotificationSubscriptionResponse{Subscription: SubscriptionToProto(sub)}), nil
}

// DeleteMyNotificationSubscription ends one of the caller's subscriptions.
func (s *ConnectServer) DeleteMyNotificationSubscription(ctx context.Context, req *connect.Request[goelandv1.DeleteMyNotificationSubscriptionRequest]) (*connect.Response[goelandv1.DeleteMyNotificationSubscriptionResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeRead)
	if err != nil {
		return nil, err
	}
	id, err := rpckit.ParseUUID(req.Msg.Id)
	if err != nil {
		return nil, err
	}
	if err := s.service.Unsubscribe(ctx, rights.OperatorID(user), id); err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.DeleteMyNotificationSubscriptionResponse{}), nil
}

// UpdateMyNotificationDigest records the caller's digest period.
func (s *ConnectServer) UpdateMyNotificationDigest(ctx context.Context, req *connect.Request[goelandv1.UpdateMyNotificationDigestRequest]) (*connect.Response[goelandv1.UpdateMyNotificationDigestResponse], error) {
	user, err := rights.RequireCaller(ctx, rights.ScopeRead)
	if err != nil {
		return nil, err
	}
	d := req.Msg.GetDigest()
	digest, err := s.service.SetDigest(ctx, rights.OperatorID(user), Digest{PeriodHours: d.GetPeriodHours(), SendHour: d.GetSendHour()})
	if err != nil {
		return nil, s.mapError(err)
	}
	return connect.NewResponse(&goelandv1.UpdateMyNotificationDigestResponse{Digest: DigestToProto(digest)}), nil
}

// ListFailedNotifications pages the given-up e-mails for administrators.
func (s *ConnectServer) ListFailedNotifications(ctx context.Context, req *connect.Request[goelandv1.ListFailedNotificationsRequest]) (*connect.Response[goelandv1.ListFailedNotificationsResponse], error) {
	if _, err := rights.RequireCaller(ctx, rights.ScopeAdmin); err != nil {
		return nil, err
	}
	list, next, err := s.service.ListFailed(ctx, int(req.Msg.PageSize), req.Msg.PageToken)
	if err != nil {
		return nil, s.mapError(err)
	}
	out := make([]*goelandv1.NotificationDelivery, len(list))
	for i, n := range list {
		out[i] = DeliveryToProto(n)
	}
	return connect.NewResponse(&goelandv1.ListFailedNotificationsResponse{Deliveries: out, NextPageToken: next}), nil
}
