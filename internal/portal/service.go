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

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/authadapter"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// Limits of a citizen's answer or filing (the proto validates them too).
const (
	maxAnswerText   = 8000
	maxAttachments  = 10
	maxTitle        = 300
	maxFilingTitle  = 200
	maxExternalID   = 200
	maxDisableNotes = 2000
)

// DefaultFilingsPerDay is how many requests a citizen may file per day
// (GOELAND_PORTAL_MAX_FILINGS_PER_DAY).
const DefaultFilingsPerDay = 5

// Options configures the portal service.
type Options struct {
	// FilingsPerDay is how many requests a citizen may file per day (Europe/Zurich);
	// zero or less uses DefaultFilingsPerDay.
	FilingsPerDay int
}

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
	CaseTypes(ctx context.Context) ([]*CaseType, error)
	File(ctx context.Context, c *Citizen, in FilingInput, perDay int) (*RequestDetail, error)
	Withdraw(ctx context.Context, c *Citizen, in WithdrawInput) (*RequestDetail, error)
}

// Service holds the portal rules that need no database.
type Service struct {
	repo          Repository
	log           *slog.Logger
	filingsPerDay int
}

// NewService builds the portal service. A nil logger falls back to slog.Default.
func NewService(repo Repository, log *slog.Logger, opts Options) (*Service, error) {
	if repo == nil {
		return nil, errors.New("portal repository is required")
	}
	if log == nil {
		log = slog.Default()
	}
	if opts.FilingsPerDay <= 0 {
		opts.FilingsPerDay = DefaultFilingsPerDay
	}
	return &Service{repo: repo, log: log, filingsPerDay: opts.FilingsPerDay}, nil
}

// Citizen resolves an authenticated caller as a citizen: its token must carry
// rights.ScopePortal itself (an employee's, even an administrator's, is refused)
// and its id an active portal account.
func (s *Service) Citizen(ctx context.Context, user *authadapter.AuthenticatedUser) (*Citizen, error) {
	if !rights.IsPortalUser(user) || user.AppUserID <= 0 {
		return nil, fmt.Errorf("%w: the portal is for citizens", apperr.ErrPermissionDenied)
	}
	return s.repo.Citizen(ctx, strconv.FormatInt(user.AppUserID, 10))
}

// ListRequests returns the citizen's requests.
func (s *Service) ListRequests(ctx context.Context, c *Citizen) ([]*Request, error) {
	return s.repo.ListRequests(ctx, c)
}

// RequestDetail returns one of the citizen's requests (apperr.ErrNotFound for any other case).
func (s *Service) RequestDetail(ctx context.Context, c *Citizen, caseID uuid.UUID) (*RequestDetail, error) {
	return s.repo.RequestDetail(ctx, c, caseID)
}

// Answer records the citizen's answer to a shared request for more information.
func (s *Service) Answer(ctx context.Context, c *Citizen, in AnswerInput) (*RequestDetail, error) {
	in.Text = strings.TrimSpace(in.Text)
	if in.Text == "" || utf8.RuneCountInString(in.Text) > maxAnswerText {
		return nil, fmt.Errorf("%w: the answer needs a text of at most %d characters", apperr.ErrInvalidInput, maxAnswerText)
	}
	if err := normalizeAttachments(in.Attachments); err != nil {
		return nil, err
	}
	return s.repo.Answer(ctx, c, in)
}

// normalizeAttachments trims the titles and checks the attachments of an
// answer or a filing: at most maxAttachments, each with its upload and a
// title, never the same file twice.
func normalizeAttachments(list []Attachment) error {
	if len(list) > maxAttachments {
		return fmt.Errorf("%w: at most %d attachments", apperr.ErrInvalidInput, maxAttachments)
	}
	seen := map[uuid.UUID]bool{}
	for i := range list {
		a := &list[i]
		a.Title = strings.TrimSpace(a.Title)
		if a.Title == "" || utf8.RuneCountInString(a.Title) > maxTitle || a.ContentBlobID == uuid.Nil {
			return fmt.Errorf("%w: each attachment needs its upload and a title of at most %d characters", apperr.ErrInvalidInput, maxTitle)
		}
		if seen[a.ContentBlobID] {
			return fmt.Errorf("%w: the same file is attached twice", apperr.ErrInvalidInput)
		}
		seen[a.ContentBlobID] = true
	}
	return nil
}

// CaseTypes returns the kinds of request a citizen may file.
func (s *Service) CaseTypes(ctx context.Context) ([]*CaseType, error) {
	return s.repo.CaseTypes(ctx)
}

// File records a new request of the citizen (GLD-101), within its daily quota.
func (s *Service) File(ctx context.Context, c *Citizen, in FilingInput) (*RequestDetail, error) {
	in.CaseTypeCode = strings.TrimSpace(in.CaseTypeCode)
	in.Title = strings.TrimSpace(in.Title)
	in.Text = strings.TrimSpace(in.Text)
	switch {
	case in.CaseTypeCode == "":
		return nil, fmt.Errorf("%w: choose the kind of request", apperr.ErrInvalidInput)
	case in.Title == "" || utf8.RuneCountInString(in.Title) > maxFilingTitle:
		return nil, fmt.Errorf("%w: the request needs a subject of at most %d characters", apperr.ErrInvalidInput, maxFilingTitle)
	case in.Text == "" || utf8.RuneCountInString(in.Text) > maxAnswerText:
		return nil, fmt.Errorf("%w: the request needs a text of at most %d characters", apperr.ErrInvalidInput, maxAnswerText)
	}
	if err := normalizeAttachments(in.Attachments); err != nil {
		return nil, err
	}
	detail, err := s.repo.File(ctx, c, in, s.filingsPerDay)
	if err != nil {
		return nil, err
	}
	s.log.Info("citizen filed a request", "case_id", detail.Request.CaseID, "type", in.CaseTypeCode)
	return detail, nil
}

// Withdraw closes a request the citizen filed while no employee has taken it in charge.
func (s *Service) Withdraw(ctx context.Context, c *Citizen, in WithdrawInput) (*RequestDetail, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || utf8.RuneCountInString(in.Reason) > maxDisableNotes {
		return nil, fmt.Errorf("%w: a reason is required (at most %d characters)", apperr.ErrInvalidInput, maxDisableNotes)
	}
	return s.repo.Withdraw(ctx, c, in)
}

// SharedContent finds a version shared with the citizen, to download.
func (s *Service) SharedContent(ctx context.Context, c *Citizen, versionID uuid.UUID) (*SharedContent, error) {
	return s.repo.SharedContent(ctx, c, versionID)
}

// Share shares exactly one entry or document version with the requester of a case.
func (s *Service) Share(ctx context.Context, in ShareInput) (*Share, *core.AuditEvent, error) {
	if (in.EntryID == nil) == (in.DocumentVersionID == nil) || in.OperatorID == "" {
		return nil, nil, fmt.Errorf("%w: share exactly one entry or one document version", apperr.ErrInvalidInput)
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
		return nil, nil, fmt.Errorf("%w: the external id is required (at most %d characters)", apperr.ErrInvalidInput, maxExternalID)
	}
	return s.repo.CreateAccount(ctx, actorID, externalID, operatorID)
}

// DisableAccount disables a portal account with a reason.
func (s *Service) DisableAccount(ctx context.Context, id uuid.UUID, operatorID, reason string) (*Account, *core.AuditEvent, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > maxDisableNotes {
		return nil, nil, fmt.Errorf("%w: a reason is required (at most %d characters)", apperr.ErrInvalidInput, maxDisableNotes)
	}
	return s.repo.DisableAccount(ctx, id, operatorID, reason)
}

// ListAccounts returns the portal accounts of an actor.
func (s *Service) ListAccounts(ctx context.Context, actorID uuid.UUID) ([]*Account, error) {
	return s.repo.ListAccounts(ctx, actorID)
}
