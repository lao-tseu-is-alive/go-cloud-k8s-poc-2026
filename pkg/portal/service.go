package portal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/pkg/core"
)

// Limits of a citizen's answer (the proto validates them too).
const (
	maxAnswerText   = 8000
	maxAttachments  = 10
	maxTitle        = 300
	maxExternalID   = 200
	maxDisableNotes = 2000
)

// Repository is the portal storage.
type Repository interface {
	Citizen(ctx context.Context, externalID string) (*Citizen, error)
	ListRequests(ctx context.Context, c *Citizen) ([]*Request, error)
	RequestDetail(ctx context.Context, c *Citizen, caseID uuid.UUID) (*RequestDetail, error)
	Answer(ctx context.Context, c *Citizen, in AnswerInput) (*RequestDetail, error)
	SharedContent(ctx context.Context, c *Citizen, versionID uuid.UUID) (*SharedContent, error)
	Share(ctx context.Context, in ShareInput) (*Share, *core.AuditEvent, error)
	ListShares(ctx context.Context, caseID uuid.UUID) ([]*Share, bool, error)
	CreateAccount(ctx context.Context, actorID uuid.UUID, externalID, operatorID string) (*Account, *core.AuditEvent, error)
	DisableAccount(ctx context.Context, id uuid.UUID, operatorID, reason string) (*Account, *core.AuditEvent, error)
	ListAccounts(ctx context.Context, actorID uuid.UUID) ([]*Account, error)
}

// Service holds the portal rules that need no database.
type Service struct {
	repo Repository
	log  *slog.Logger
}

// NewService builds the portal service. A nil logger falls back to slog.Default.
func NewService(repo Repository, log *slog.Logger) (*Service, error) {
	if repo == nil {
		return nil, errors.New("portal repository is required")
	}
	if log == nil {
		log = slog.Default()
	}
	return &Service{repo: repo, log: log}, nil
}

// Citizen resolves an authenticated caller as a citizen: its token must carry
// core.ScopePortal itself (an employee's, even an administrator's, is refused)
// and its id an active portal account.
func (s *Service) Citizen(ctx context.Context, user *authadapter.AuthenticatedUser) (*Citizen, error) {
	if !core.IsPortalUser(user) || user.AppUserID <= 0 {
		return nil, fmt.Errorf("%w: the portal is for citizens", core.ErrPermissionDenied)
	}
	return s.repo.Citizen(ctx, strconv.FormatInt(user.AppUserID, 10))
}

// ListRequests returns the citizen's requests.
func (s *Service) ListRequests(ctx context.Context, c *Citizen) ([]*Request, error) {
	return s.repo.ListRequests(ctx, c)
}

// RequestDetail returns one of the citizen's requests (core.ErrNotFound for any other case).
func (s *Service) RequestDetail(ctx context.Context, c *Citizen, caseID uuid.UUID) (*RequestDetail, error) {
	return s.repo.RequestDetail(ctx, c, caseID)
}

// Answer records the citizen's answer to a shared request for more information.
func (s *Service) Answer(ctx context.Context, c *Citizen, in AnswerInput) (*RequestDetail, error) {
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" || utf8.RuneCountInString(in.Text) > maxAnswerText {
		return nil, fmt.Errorf("%w: the answer needs a text of at most %d characters", core.ErrInvalidInput, maxAnswerText)
	}
	if len(in.Attachments) > maxAttachments {
		return nil, fmt.Errorf("%w: at most %d attachments", core.ErrInvalidInput, maxAttachments)
	}
	seen := map[uuid.UUID]bool{}
	for i := range in.Attachments {
		a := &in.Attachments[i]
		a.Title = strings.TrimSpace(a.Title)
		if a.Title == "" || utf8.RuneCountInString(a.Title) > maxTitle || a.ContentBlobID == uuid.Nil {
			return nil, fmt.Errorf("%w: each attachment needs its upload and a title of at most %d characters", core.ErrInvalidInput, maxTitle)
		}
		if seen[a.ContentBlobID] {
			return nil, fmt.Errorf("%w: the same file is attached twice", core.ErrInvalidInput)
		}
		seen[a.ContentBlobID] = true
	}
	return s.repo.Answer(ctx, c, in)
}

// SharedContent finds a version shared with the citizen, to download.
func (s *Service) SharedContent(ctx context.Context, c *Citizen, versionID uuid.UUID) (*SharedContent, error) {
	return s.repo.SharedContent(ctx, c, versionID)
}

// Share shares exactly one entry or document version with the requester of a case.
func (s *Service) Share(ctx context.Context, in ShareInput) (*Share, *core.AuditEvent, error) {
	if (in.EntryID == nil) == (in.DocumentVersionID == nil) || in.OperatorID == "" {
		return nil, nil, fmt.Errorf("%w: share exactly one entry or one document version", core.ErrInvalidInput)
	}
	return s.repo.Share(ctx, in)
}

// ListShares returns what was shared with the requester of a case.
func (s *Service) ListShares(ctx context.Context, caseID uuid.UUID) ([]*Share, bool, error) {
	return s.repo.ListShares(ctx, caseID)
}

// CreateAccount gives a person actor a portal account.
func (s *Service) CreateAccount(ctx context.Context, actorID uuid.UUID, externalID, operatorID string) (*Account, *core.AuditEvent, error) {
	externalID = strings.TrimSpace(externalID)
	if externalID == "" || utf8.RuneCountInString(externalID) > maxExternalID {
		return nil, nil, fmt.Errorf("%w: the external id is required (at most %d characters)", core.ErrInvalidInput, maxExternalID)
	}
	return s.repo.CreateAccount(ctx, actorID, externalID, operatorID)
}

// DisableAccount disables a portal account with a reason.
func (s *Service) DisableAccount(ctx context.Context, id uuid.UUID, operatorID, reason string) (*Account, *core.AuditEvent, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxDisableNotes {
		return nil, nil, fmt.Errorf("%w: a reason is required (at most %d characters)", core.ErrInvalidInput, maxDisableNotes)
	}
	return s.repo.DisableAccount(ctx, id, operatorID, reason)
}

// ListAccounts returns the portal accounts of an actor.
func (s *Service) ListAccounts(ctx context.Context, actorID uuid.UUID) ([]*Account, error) {
	return s.repo.ListAccounts(ctx, actorID)
}
