package api

import (
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"gatewayx/internal/database/db"
	"gatewayx/internal/httpx"
)

var (
	slugRe   = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{1,30})[a-z0-9]$`)
	reserved = map[string]bool{"api": true, "admin": true, "login": true, "docs": true, "healthz": true,
		"www": true, "static": true, "assets": true, "signup": true, "metrics": true, "health": true, "app": true}
	// Precomputed so unknown-email logins cost the same as wrong-password ones.
	dummyHash, _ = hashPassword("dummy-password-for-timing")
)

type credentials struct {
	Email         string `json:"email"`
	Password      string `json:"password"`
	WorkspaceSlug string `json:"workspace_slug"`
}

type userResp struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	WorkspaceSlug string `json:"workspace_slug"`
}

func (s *Server) signup(w http.ResponseWriter, r *http.Request) {
	if !s.ipAllowed(w, r) {
		return
	}
	var in credentials
	if !decode(w, r, &in) {
		return
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(in.Email))
	if err != nil || addr.Address != strings.TrimSpace(in.Email) || len(addr.Address) > 254 {
		httpx.Error(w, http.StatusBadRequest, "invalid email")
		return
	}
	email := strings.ToLower(addr.Address)
	if n := len(in.Password); n < 10 || n > 128 {
		httpx.Error(w, http.StatusBadRequest, "password must be 10-128 characters")
		return
	}
	slug := strings.ToLower(in.WorkspaceSlug)
	if !slugRe.MatchString(slug) || strings.Contains(slug, "--") {
		httpx.Error(w, http.StatusBadRequest, "workspace_slug must be 3-32 chars: lowercase letters, digits and hyphens, not starting or ending with a hyphen")
		return
	}
	if reserved[slug] {
		httpx.Error(w, http.StatusBadRequest, "workspace_slug is reserved")
		return
	}
	release, ok := s.thr.acquire(r.Context())
	if !ok {
		httpx.Error(w, http.StatusServiceUnavailable, "service busy")
		return
	}
	hash, err := hashPassword(in.Password)
	release()
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	u, err := s.q.CreateUser(r.Context(), db.CreateUserParams{Email: email, WorkspaceSlug: slug, PasswordHash: hash})
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			httpx.Error(w, http.StatusConflict, "email or workspace_slug already taken")
			return
		}
		s.Log.Error("signup failed", "request_id", reqID(r), "err_class", errClass(err))
		httpx.Error(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !s.startSession(w, r, u) {
		return
	}
	httpx.JSON(w, http.StatusCreated, toUserResp(u))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.ipAllowed(w, r) {
		return
	}
	var in credentials
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if s.thr.emailLocked(email) {
		tooMany(w)
		return
	}
	u, err := s.q.GetUserByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	release, ok := s.thr.acquire(r.Context())
	if !ok {
		httpx.Error(w, http.StatusServiceUnavailable, "service busy")
		return
	}
	hash := dummyHash // unknown email costs the same as a wrong password
	if err == nil {
		hash = u.PasswordHash
	}
	good := verifyPassword(in.Password, hash)
	release()
	if err != nil || !good {
		s.thr.recordFailure(email)
		httpx.Error(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	s.thr.clearFailures(email)
	if !s.startSession(w, r, u) {
		return
	}
	httpx.JSON(w, http.StatusOK, toUserResp(u))
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u db.User) bool {
	// Replace any session the browser already holds (prevents fixation/reuse).
	_ = s.sess.destroy(r.Context(), w, r)
	err := s.sess.create(r.Context(), w, session{UserID: uuid.UUID(u.ID.Bytes).String(), Email: u.Email, Slug: u.WorkspaceSlug})
	if err != nil {
		s.Log.Error("session create failed", "request_id", reqID(r), "err_class", errClass(err))
		httpx.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return false
	}
	return true
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.sess.destroy(r.Context(), w, r); err != nil {
		// Cookie is cleared but the server-side session may still exist: say so.
		httpx.Error(w, http.StatusServiceUnavailable, "service unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	ss := sessionFrom(r)
	httpx.JSON(w, http.StatusOK, userResp{ID: ss.UserID, Email: ss.Email, WorkspaceSlug: ss.Slug})
}

func toUserResp(u db.User) userResp {
	return userResp{ID: uuid.UUID(u.ID.Bytes).String(), Email: u.Email, WorkspaceSlug: u.WorkspaceSlug}
}

func userUUID(ss *session) pgtype.UUID {
	id, _ := uuid.Parse(ss.UserID)
	return pgtype.UUID{Bytes: id, Valid: true}
}
