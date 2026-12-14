package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/folio/folio/services/api/internal/auth"
	"github.com/folio/folio/services/api/internal/db"
	"github.com/folio/folio/services/api/internal/db/gen"
	"github.com/folio/folio/services/api/internal/domain/money"
	"github.com/folio/folio/services/api/internal/httpx"
	"github.com/folio/folio/services/api/internal/storage"
)

const (
	defaultWorkspaceName = "Personal"
	defaultLocale        = "en-DE"
	// Apple private relay can omit the email claim; users.email is NOT NULL.
	missingEmailDomain = "@no-email.folio.invalid"
)

var localeRe = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)

func subjectHash(sub string) string {
	h := sha256.Sum256([]byte(sub))
	return hex.EncodeToString(h[:])
}

func userDTO(u gen.User) UserDTO {
	return UserDTO{ID: u.ID, Email: u.Email, EmailMissing: strings.HasSuffix(u.Email, missingEmailDomain),
		DisplayName: u.DisplayName, Locale: u.Locale, CreatedAt: u.CreatedAt}
}

// Me returns the caller, provisioning the user and a default "Personal"
// workspace on first login (one transaction; concurrent first calls converge
// on a single user because the loser's INSERT ... ON CONFLICT waits for the
// winner's commit).
func (s *Service) Me(ctx context.Context, p auth.Principal) (MeDTO, error) {
	erased, err := s.Q.IsSubjectErased(ctx, subjectHash(p.Subject))
	if err != nil {
		return MeDTO{}, err
	}
	if erased {
		return MeDTO{}, httpx.Gone("account_erased", "this account was erased; sign in again to create a new one")
	}
	email := strings.TrimSpace(p.Email)
	if email == "" || utf8.RuneCountInString(email) > 320 {
		email = p.Subject + missingEmailDomain
	}
	var name *string
	if n := strings.TrimSpace(p.Name); n != "" && utf8.RuneCountInString(n) <= 120 {
		name = &n
	}
	var user gen.User
	err = s.tx(ctx, func(q *gen.Queries) error {
		u, err := q.CreateUserIfNotExists(ctx, gen.CreateUserIfNotExistsParams{KeycloakSub: p.Subject, Email: email, DisplayName: name, Locale: defaultLocale})
		switch {
		case err == nil:
			user = u
			ws, err := q.CreateWorkspace(ctx, gen.CreateWorkspaceParams{Name: defaultWorkspaceName, BaseCurrency: money.DefaultCurrency, CreatedBy: &u.ID})
			if err != nil {
				return err
			}
			return q.AddWorkspaceMember(ctx, gen.AddWorkspaceMemberParams{WorkspaceID: ws.ID, UserID: u.ID, Role: "owner"})
		case db.IsNotFound(err):
			if user, err = q.GetUserBySub(ctx, p.Subject); err != nil {
				return err
			}
			if p.Email != "" && user.Email != email {
				user, err = q.UpdateUserProfile(ctx, gen.UpdateUserProfileParams{ID: user.ID, Email: &email})
			}
			return err
		default:
			return err
		}
	})
	if err != nil {
		return MeDTO{}, err
	}
	return s.meDTO(ctx, user)
}

func (s *Service) meDTO(ctx context.Context, u gen.User) (MeDTO, error) {
	rows, err := s.Q.ListWorkspacesForUser(ctx, u.ID)
	if err != nil {
		return MeDTO{}, err
	}
	out := MeDTO{User: userDTO(u), Workspaces: make([]WorkspaceDTO, len(rows))}
	for i, w := range rows {
		out.Workspaces[i] = WorkspaceDTO{ID: w.ID, Name: w.Name, BaseCurrency: w.BaseCurrency, Role: w.Role, CreatedAt: w.CreatedAt}
	}
	return out, nil
}

// UpdateMeInput is the PATCH /me body.
type UpdateMeInput struct {
	DisplayName *string `json:"display_name"`
	Locale      *string `json:"locale"`
}

// UpdateMe changes profile fields.
func (s *Service) UpdateMe(ctx context.Context, p auth.Principal, in UpdateMeInput) (MeDTO, error) {
	if in.DisplayName != nil {
		n := strings.TrimSpace(*in.DisplayName)
		if n == "" || utf8.RuneCountInString(n) > 120 {
			return MeDTO{}, httpx.Validation("display_name must be 1-120 characters")
		}
		in.DisplayName = &n
	}
	if in.Locale != nil && !localeRe.MatchString(*in.Locale) {
		return MeDTO{}, httpx.Validation("locale must look like en-DE")
	}
	u, err := s.Q.GetUserBySub(ctx, p.Subject)
	if err != nil {
		return MeDTO{}, mapDBError(err, "user")
	}
	u, err = s.Q.UpdateUserProfile(ctx, gen.UpdateUserProfileParams{ID: u.ID, DisplayName: in.DisplayName, Locale: in.Locale})
	if err != nil {
		return MeDTO{}, err
	}
	return s.meDTO(ctx, u)
}

// ErasureReport describes a completed GDPR erasure.
type ErasureReport struct {
	WorkspacesDeleted int  `json:"workspaces_deleted"`
	ObjectsDeleted    int  `json:"objects_deleted"`
	IdentityDeleted   bool `json:"identity_deleted"`
}

// DeleteMe performs GDPR Art. 17 erasure:
//  1. one DB transaction deletes every workspace the caller is the only member
//     of (cascading through all tenant data), the user row (memberships of
//     shared workspaces cascade) and records a subject tombstone;
//  2. all objects under those workspaces' storage prefixes are deleted;
//  3. the Keycloak identity is deleted.
//
// If step 2 or 3 fails, the database erasure has already happened; the error
// says what remains so it can be retried by an operator.
func (s *Service) DeleteMe(ctx context.Context, p auth.Principal) (ErasureReport, error) {
	var rep ErasureReport
	u, err := s.Q.GetUserBySub(ctx, p.Subject)
	if err != nil && !db.IsNotFound(err) {
		return rep, err
	}
	var prefixes []string
	if err == nil {
		err = s.tx(ctx, func(q *gen.Queries) error {
			ws, err := q.ListSoleMemberWorkspaces(ctx, u.ID)
			if err != nil {
				return err
			}
			for _, w := range ws {
				if _, err := q.DeleteWorkspace(ctx, w); err != nil {
					return err
				}
				prefixes = append(prefixes, storage.WorkspacePrefix(w))
			}
			rep.WorkspacesDeleted = len(ws)
			if _, err := q.DeleteUser(ctx, u.ID); err != nil {
				return err
			}
			return q.InsertErasedSubject(ctx, subjectHash(p.Subject))
		})
		if err != nil {
			return rep, err
		}
	} else if err := s.Q.InsertErasedSubject(ctx, subjectHash(p.Subject)); err != nil {
		return rep, err
	}

	var errs []error
	for _, prefix := range prefixes {
		n, err := s.Store.DeletePrefix(ctx, prefix)
		rep.ObjectsDeleted += n
		if err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return rep, httpx.Upstream("storage_erasure_incomplete", "account data was erased but some stored files could not be deleted", errors.Join(errs...))
	}
	if s.IdP == nil {
		return rep, httpx.Upstream("identity_erasure_unavailable", "account data was erased but the identity provider is not configured", nil)
	}
	if err := s.IdP.DeleteUser(ctx, p.Subject); err != nil {
		return rep, httpx.Upstream("identity_erasure_failed", "account data was erased but the login identity could not be deleted", err)
	}
	rep.IdentityDeleted = true
	s.Log.InfoContext(ctx, "gdpr erasure completed", "workspaces", rep.WorkspacesDeleted, "objects", rep.ObjectsDeleted)
	return rep, nil
}

// ListWorkspaces returns the caller's workspaces.
func (s *Service) ListWorkspaces(ctx context.Context, p auth.Principal) ([]WorkspaceDTO, error) {
	u, err := s.Q.GetUserBySub(ctx, p.Subject)
	if err != nil {
		if db.IsNotFound(err) {
			return []WorkspaceDTO{}, nil
		}
		return nil, err
	}
	me, err := s.meDTO(ctx, u)
	return me.Workspaces, err
}

// WorkspaceInput is the body of POST/PATCH /workspaces.
type WorkspaceInput struct {
	Name         *string `json:"name"`
	BaseCurrency *string `json:"base_currency"`
}

func (in *WorkspaceInput) validate(create bool) error {
	if in.Name != nil {
		n := strings.Join(strings.Fields(*in.Name), " ")
		if n == "" || utf8.RuneCountInString(n) > 120 {
			return httpx.Validation("name must be 1-120 characters")
		}
		in.Name = &n
	} else if create {
		return httpx.Validation("name is required")
	}
	if in.BaseCurrency != nil {
		c := strings.ToUpper(strings.TrimSpace(*in.BaseCurrency))
		if err := money.ValidateCurrency(c); err != nil {
			return httpx.ValidationErr("base_currency must be an ISO 4217 code", err)
		}
		in.BaseCurrency = &c
	}
	return nil
}

// CreateWorkspace creates a workspace owned by the caller.
func (s *Service) CreateWorkspace(ctx context.Context, p auth.Principal, in WorkspaceInput) (WorkspaceDTO, error) {
	if err := in.validate(true); err != nil {
		return WorkspaceDTO{}, err
	}
	ccy := money.DefaultCurrency
	if in.BaseCurrency != nil {
		ccy = *in.BaseCurrency
	}
	u, err := s.Q.GetUserBySub(ctx, p.Subject)
	if err != nil {
		if db.IsNotFound(err) {
			return WorkspaceDTO{}, httpx.Forbidden("call GET /api/v1/me first to provision your account")
		}
		return WorkspaceDTO{}, err
	}
	var out WorkspaceDTO
	err = s.tx(ctx, func(q *gen.Queries) error {
		w, err := q.CreateWorkspace(ctx, gen.CreateWorkspaceParams{Name: *in.Name, BaseCurrency: ccy, CreatedBy: &u.ID})
		if err != nil {
			return err
		}
		out = WorkspaceDTO{ID: w.ID, Name: w.Name, BaseCurrency: w.BaseCurrency, Role: "owner", CreatedAt: w.CreatedAt}
		return q.AddWorkspaceMember(ctx, gen.AddWorkspaceMemberParams{WorkspaceID: w.ID, UserID: u.ID, Role: "owner"})
	})
	return out, err
}

// UpdateWorkspace renames a workspace or changes its base currency. The base
// currency is frozen once bills exist: stored base amounts would be wrong.
func (s *Service) UpdateWorkspace(ctx context.Context, t Tenant, in WorkspaceInput) (WorkspaceDTO, error) {
	if !t.CanAdmin() {
		return WorkspaceDTO{}, httpx.Forbidden("only owners and admins can change workspace settings")
	}
	if err := in.validate(false); err != nil {
		return WorkspaceDTO{}, err
	}
	if in.BaseCurrency != nil && *in.BaseCurrency != t.BaseCurrency {
		n, err := s.Q.CountWorkspaceBills(ctx, t.WorkspaceID)
		if err != nil {
			return WorkspaceDTO{}, err
		}
		if n > 0 {
			return WorkspaceDTO{}, httpx.Conflict("base_currency_locked", "the base currency cannot change once the workspace has bills")
		}
	}
	w, err := s.Q.UpdateWorkspace(ctx, gen.UpdateWorkspaceParams{WorkspaceID: t.WorkspaceID, Name: in.Name, BaseCurrency: in.BaseCurrency})
	if err != nil {
		return WorkspaceDTO{}, mapDBError(err, "workspace")
	}
	return WorkspaceDTO{ID: w.ID, Name: w.Name, BaseCurrency: w.BaseCurrency, Role: t.Role, CreatedAt: w.CreatedAt}, nil
}
