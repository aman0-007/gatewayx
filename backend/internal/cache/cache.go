// Package cache is the Redis-backed response cache of the data plane (SPEC
// section 6). It stores only 200 responses to plain GETs that cannot be
// private. When unsure, a response is not cached.
package cache

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"context"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"

	"gatewayx/internal/routecache"
)

const (
	tagEntry = 'E'
	tagVary  = 'V'
	// After a Redis error the cache is skipped for this long, so an outage
	// doesn't cost a timeout per request.
	downFor = 500 * time.Millisecond
)

// Cache serves and fills cached responses.
type Cache struct {
	rdb       *redis.Client
	timeout   time.Duration
	maxBody   int64
	sf        singleflight.Group
	downUntil atomic.Int64 // unix nanos
}

func New(rdb *redis.Client, redisTimeout time.Duration, maxBody int64) *Cache {
	return &Cache{rdb: rdb, timeout: redisTimeout, maxBody: maxBody}
}

// Version hashes the route fields that affect cached content, so editing a
// route invalidates its cache without any stored version counter.
func Version(r routecache.Route) string {
	h := sha256.New()
	for _, s := range []string{r.TargetURL, strconv.Itoa(int(r.CacheTTLSec)), strconv.FormatBool(r.IsActive),
		strconv.Itoa(int(r.TimeoutMs)), strconv.Itoa(int(r.MaxConcurrent))} {
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)[:8])
}

type entry struct {
	header http.Header
	body   []byte
	vary   []string // canonical names from the response's Vary
	varyID string   // hash of the leader's values for vary (singleflight followers compare it)
	ttl    time.Duration
}

// Serve answers from the cache or calls upstream. upstream must write a normal
// proxied response to the writer it is given. onHit runs when the response
// came from the cache (or from a collapsed in-flight request).
func (c *Cache) Serve(w http.ResponseWriter, r *http.Request, route routecache.Route, onHit func(), upstream func(http.ResponseWriter, *http.Request)) {
	if route.CacheTTLSec <= 0 {
		upstream(w, r)
		return
	}
	bypass := func() {
		cw := &capWriter{ResponseWriter: w, noStore: true}
		upstream(cw, r)
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	if r.Method != http.MethodGet || err != nil || r.Header.Get("Authorization") != "" ||
		len(r.Header.Values("Cookie")) > 0 || r.Header.Get("Range") != "" || c.rdb == nil || c.isDown() {
		bypass()
		return
	}
	base := baseKey(route, r, q)

	ent, err := c.lookup(r, base)
	if err != nil {
		c.markDown()
		bypass()
		return
	}
	if ent != nil {
		onHit()
		write(w, r, ent, "HIT")
		return
	}

	led := false
	var panicVal any
	v, _, _ := c.sf.Do(base, func() (any, error) {
		led = true
		defer func() {
			if p := recover(); p != nil {
				panicVal = p // keep followers from inheriting the panic
			}
		}()
		return c.fetch(w, r, route, base, upstream), nil
	})
	if led {
		if panicVal != nil {
			panic(panicVal)
		}
		return
	}
	// Follower: use the leader's response only if it was cacheable and is
	// the same Vary variant as this request.
	if e, _ := v.(*entry); e != nil && varyID(r, e.vary) == e.varyID {
		onHit()
		write(w, r, e, "HIT")
		return
	}
	cw := &capWriter{ResponseWriter: w, noStore: true}
	upstream(cw, r)
}

// fetch runs the upstream call for the singleflight leader. The response is
// streamed to the leader's client as it arrives and copied aside; it is
// stored (and shared with followers) only if it turns out to be cacheable.
func (c *Cache) fetch(w http.ResponseWriter, r *http.Request, route routecache.Route, base string, upstream func(http.ResponseWriter, *http.Request)) *entry {
	cw := &capWriter{ResponseWriter: w, max: c.maxBody, pre: w.Header().Clone(), routeTTL: time.Duration(route.CacheTTLSec) * time.Second}
	upstream(cw, r)
	ent := cw.entry()
	if ent == nil {
		return nil
	}
	ent.varyID = varyID(r, ent.vary)
	if err := c.store(r, base, ent); err != nil {
		c.markDown()
	}
	return ent
}

func (c *Cache) isDown() bool { return time.Now().UnixNano() < c.downUntil.Load() }
func (c *Cache) markDown()    { c.downUntil.Store(time.Now().Add(downFor).UnixNano()) }

func baseKey(route routecache.Route, r *http.Request, q url.Values) string {
	h := sha256.New()
	for _, s := range []string{route.ID, Version(route), r.Method, r.URL.Path, q.Encode()} { // Encode sorts by key
		h.Write([]byte(s))
		h.Write([]byte{0})
	}
	return "gw:cache:" + hex.EncodeToString(h.Sum(nil))
}

// varyID hashes the request's values for the given header names.
func varyID(r *http.Request, names []string) string {
	if len(names) == 0 {
		return ""
	}
	h := sha256.New()
	for _, n := range names {
		h.Write([]byte(n))
		h.Write([]byte{0})
		h.Write([]byte(strings.TrimSpace(strings.Join(r.Header.Values(n), ","))))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func variantKey(base string, r *http.Request, names []string) string {
	return base + ":" + varyID(r, names)
}

func (c *Cache) lookup(r *http.Request, base string) (*entry, error) {
	ctx, cancel := context.WithTimeout(r.Context(), c.timeout)
	defer cancel()
	raw, err := c.rdb.Get(ctx, base).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, nil
	}
	if raw[0] == tagVary {
		names := strings.Split(string(raw[1:]), ",")
		raw, err = c.rdb.Get(ctx, variantKey(base, r, names)).Bytes()
		if errors.Is(err, redis.Nil) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
	}
	return decode(raw), nil // a corrupt value decodes to nil: treated as a miss
}

func (c *Cache) store(r *http.Request, base string, e *entry) error {
	// Writes carry up to maxBody bytes, so allow more time than a read.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), c.timeout*4)
	defer cancel()
	pipe := c.rdb.Pipeline()
	if len(e.vary) == 0 {
		pipe.Set(ctx, base, encode(e), e.ttl)
	} else {
		pipe.Set(ctx, variantKey(base, r, e.vary), encode(e), e.ttl)
		pipe.Set(ctx, base, append([]byte{tagVary}, strings.Join(e.vary, ",")...), e.ttl)
	}
	_, err := pipe.Exec(ctx)
	return err
}

func encode(e *entry) []byte {
	hj, _ := json.Marshal(e.header)
	b := make([]byte, 0, 5+len(hj)+len(e.body))
	b = append(b, tagEntry)
	b = binary.BigEndian.AppendUint32(b, uint32(len(hj)))
	b = append(b, hj...)
	return append(b, e.body...)
}

func decode(raw []byte) *entry {
	if len(raw) < 5 || raw[0] != tagEntry {
		return nil
	}
	n := int(binary.BigEndian.Uint32(raw[1:5]))
	if n < 0 || 5+n > len(raw) {
		return nil
	}
	var h http.Header
	if json.Unmarshal(raw[5:5+n], &h) != nil {
		return nil
	}
	return &entry{header: h, body: raw[5+n:]}
}

// skipOnReplay lists headers that belong to the current request, not to the
// stored response.
func skipOnReplay(k string) bool {
	return k == "X-Request-Id" || k == "X-Cache" || strings.HasPrefix(k, "X-Ratelimit-")
}

func write(w http.ResponseWriter, r *http.Request, e *entry, xcache string) {
	h := w.Header()
	for k, vs := range e.header {
		if skipOnReplay(k) {
			continue
		}
		h[k] = append([]string(nil), vs...)
	}
	h.Set("X-Cache", xcache)
	if inm := r.Header.Get("If-None-Match"); inm != "" && etagMatch(inm, h.Get("ETag")) {
		h.Del("Content-Length")
		h.Del("Content-Type")
		h.Del("Content-Encoding")
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(e.body)
}

// etagMatch implements If-None-Match with weak comparison.
func etagMatch(inm, etag string) bool {
	if etag == "" {
		return false
	}
	if strings.TrimSpace(inm) == "*" {
		return true
	}
	want := strings.TrimPrefix(etag, "W/")
	for _, t := range strings.Split(inm, ",") {
		if strings.TrimPrefix(strings.TrimSpace(t), "W/") == want {
			return true
		}
	}
	return false
}

// capWriter streams the response to the client while recording it. Recording
// stops as soon as the response proves uncacheable or too large.
type capWriter struct {
	http.ResponseWriter
	max      int64
	pre      http.Header
	routeTTL time.Duration
	noStore  bool // never record (bypass paths)

	wrote  bool
	skip   bool
	status int
	hdr    http.Header
	vary   []string
	ttl    time.Duration
	body   bytes.Buffer
}

func (cw *capWriter) WriteHeader(code int) {
	if cw.wrote {
		cw.ResponseWriter.WriteHeader(code)
		return
	}
	if code >= 100 && code < 200 && code != http.StatusSwitchingProtocols {
		cw.ResponseWriter.WriteHeader(code) // informational; the real header follows
		return
	}
	cw.wrote = true
	cw.status = code
	h := cw.Header()
	h.Set("X-Cache", "MISS")
	if cw.noStore || code != http.StatusOK {
		cw.skip = true
	} else if ttl, vary, ok := cacheable(h, cw.routeTTL); !ok {
		cw.skip = true
	} else if cl := h.Get("Content-Length"); cl != "" && !lengthOK(cl, cw.max) {
		cw.skip = true
	} else {
		cw.ttl, cw.vary = ttl, vary
		cw.hdr = cleanHeader(h, cw.pre)
	}
	cw.ResponseWriter.WriteHeader(code)
}

func (cw *capWriter) Write(b []byte) (int, error) {
	if !cw.wrote {
		cw.WriteHeader(http.StatusOK)
	}
	if !cw.skip {
		if int64(cw.body.Len()+len(b)) > cw.max {
			cw.skip = true
			cw.body = bytes.Buffer{}
		} else {
			cw.body.Write(b)
		}
	}
	return cw.ResponseWriter.Write(b)
}

func (cw *capWriter) Flush() {
	if f, ok := cw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the real writer.
func (cw *capWriter) Unwrap() http.ResponseWriter { return cw.ResponseWriter }

// entry returns the recorded response, or nil when it must not be stored.
func (cw *capWriter) entry() *entry {
	if !cw.wrote || cw.skip || cw.status != http.StatusOK || cw.ttl <= 0 {
		return nil
	}
	if cl := cw.hdr.Get("Content-Length"); cl != "" {
		if n, err := strconv.Atoi(cl); err != nil || n != cw.body.Len() {
			return nil // truncated or inconsistent
		}
	}
	return &entry{header: cw.hdr, body: cw.body.Bytes(), vary: cw.vary, ttl: cw.ttl}
}

func lengthOK(cl string, max int64) bool {
	n, err := strconv.ParseInt(cl, 10, 64)
	return err == nil && n >= 0 && n <= max
}

// cleanHeader copies the response's own headers: it drops what was on the
// writer before the upstream call (request ID, rate-limit headers) and
// per-response fields that must not be replayed.
func cleanHeader(cur, pre http.Header) http.Header {
	out := http.Header{}
	for k, vs := range cur {
		if p := pre[k]; len(p) > 0 && len(vs) >= len(p) {
			vs = vs[len(p):]
		}
		if len(vs) == 0 || skipOnReplay(k) || k == "Date" || k == "Age" || k == "Connection" || k == "Keep-Alive" {
			continue
		}
		out[k] = append([]string(nil), vs...)
	}
	return out
}

// cacheable applies the SPEC section 6 response rules. It returns the TTL
// (the lower of the route TTL and the upstream max-age) and the Vary names.
func cacheable(h http.Header, routeTTL time.Duration) (time.Duration, []string, bool) {
	if len(h.Values("Set-Cookie")) > 0 || len(h.Values("Set-Cookie2")) > 0 || len(h.Values("Trailer")) > 0 {
		return 0, nil, false
	}
	if strings.HasPrefix(strings.ToLower(h.Get("Content-Type")), "text/event-stream") {
		return 0, nil, false
	}
	for _, p := range h.Values("Pragma") {
		if strings.Contains(strings.ToLower(p), "no-cache") {
			return 0, nil, false
		}
	}
	var vary []string
	for _, v := range h.Values("Vary") {
		for _, n := range strings.Split(v, ",") {
			n = strings.TrimSpace(n)
			if n == "*" {
				return 0, nil, false
			}
			if n != "" {
				vary = append(vary, http.CanonicalHeaderKey(n))
			}
		}
	}
	sort.Strings(vary)
	vary = dedupe(vary)

	ttl := routeTTL
	maxAge, sMax := time.Duration(-1), time.Duration(-1)
	for _, cc := range h.Values("Cache-Control") {
		for _, d := range strings.Split(cc, ",") {
			name, val, _ := strings.Cut(strings.TrimSpace(strings.ToLower(d)), "=")
			switch name {
			case "private", "no-store", "no-cache":
				return 0, nil, false
			case "max-age", "s-maxage":
				n, err := strconv.ParseInt(strings.Trim(val, `"`), 10, 64)
				if err != nil || n < 0 {
					return 0, nil, false // malformed: unsure, don't cache
				}
				if name == "max-age" {
					maxAge = time.Duration(n) * time.Second
				} else {
					sMax = time.Duration(n) * time.Second
				}
			}
		}
	}
	if sMax >= 0 { // shared caches prefer s-maxage
		maxAge = sMax
	}
	if maxAge >= 0 {
		if age, err := strconv.ParseInt(h.Get("Age"), 10, 64); err == nil && age > 0 {
			maxAge -= time.Duration(age) * time.Second
		}
		if maxAge < ttl {
			ttl = maxAge
		}
	}
	return ttl, vary, ttl > 0
}

func dedupe(s []string) []string {
	out := s[:0]
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}
