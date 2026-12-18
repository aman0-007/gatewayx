package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
)

const cookieName = "gwx_session"

type session struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	Slug   string `json:"workspace_slug"`
}

type sessionStore struct {
	rdb     *redis.Client
	ttl     time.Duration
	timeout time.Duration
	secure  bool
}

// The Redis key is the SHA-256 of the cookie token, so a Redis dump alone
// cannot be replayed as a session.
func sessKey(token string) string {
	h := sha256.Sum256([]byte(token))
	return "gw:sess:" + hex.EncodeToString(h[:])
}

func (s *sessionStore) create(ctx context.Context, w http.ResponseWriter, sess session) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	b, _ := json.Marshal(sess)
	rctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	if err := s.rdb.Set(rctx, sessKey(token), b, s.ttl).Err(); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: int(s.ttl.Seconds()),
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
	return nil
}

var errNoSession = errors.New("no session")

func (s *sessionStore) get(ctx context.Context, r *http.Request) (*session, error) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" {
		return nil, errNoSession
	}
	rctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	b, err := s.rdb.Get(rctx, sessKey(c.Value)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, errNoSession
	}
	if err != nil {
		return nil, err // Redis problem: caller returns 503, not 401
	}
	var sess session
	if json.Unmarshal(b, &sess) != nil {
		return nil, errNoSession
	}
	return &sess, nil
}

func (s *sessionStore) destroy(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
		rctx, cancel := context.WithTimeout(ctx, s.timeout)
		_ = s.rdb.Del(rctx, sessKey(c.Value)).Err()
		cancel()
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
}
