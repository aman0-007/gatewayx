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

// maxSessionAge is the absolute lifetime; SessionTTL is the idle timeout and
// is renewed on every use.
const maxSessionAge = 30 * 24 * time.Hour

type session struct {
	Created int64  `json:"created,omitempty"` // unix seconds; 0 for sessions made before this field existed
	UserID  string `json:"user_id"`
	Email   string `json:"email"`
	Slug    string `json:"workspace_slug"`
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
	sess.Created = time.Now().Unix()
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
	b, err := s.rdb.GetEx(rctx, sessKey(c.Value), s.ttl).Bytes() // sliding idle timeout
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
	if sess.Created > 0 && time.Since(time.Unix(sess.Created, 0)) > maxSessionAge {
		_ = s.rdb.Del(rctx, sessKey(c.Value)).Err()
		return nil, errNoSession
	}
	return &sess, nil
}

// destroy clears the cookie and deletes the server-side session. It returns
// the Redis error, if any: the cookie is cleared either way.
func (s *sessionStore) destroy(ctx context.Context, w http.ResponseWriter, r *http.Request) (derr error) {
	if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
		rctx, cancel := context.WithTimeout(ctx, s.timeout)
		derr = s.rdb.Del(rctx, sessKey(c.Value)).Err()
		cancel()
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
	return derr
}
