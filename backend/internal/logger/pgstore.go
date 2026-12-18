package logger

import (
	"context"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"gatewayx/internal/database/db"
)

// PGStore persists recorder output through the sqlc queries.
type PGStore struct{ Q *db.Queries }

func pgUUID(s string) pgtype.UUID {
	id, err := uuid.Parse(s)
	if err != nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func (s PGStore) InsertLogs(ctx context.Context, es []Entry) error {
	rows := make([]db.InsertRequestLogsParams, len(es))
	for i, e := range es {
		var ip *netip.Addr
		if e.ClientIP.IsValid() {
			a := e.ClientIP
			ip = &a
		}
		rows[i] = db.InsertRequestLogsParams{
			UserID: pgUUID(e.UserID), RouteID: pgUUID(e.RouteID), ApiKeyID: pgUUID(e.APIKeyID),
			RequestID: e.RequestID, Method: e.Method, Path: e.Path, StatusCode: int32(e.Status),
			LatencyMs: int32(e.LatencyMs), CacheHit: e.CacheHit, ClientIp: ip, CreatedAt: ts(e.At),
		}
	}
	_, err := s.Q.InsertRequestLogs(ctx, rows)
	return err
}

func (s PGStore) UpsertStats(ctx context.Context, r StatRow) error {
	return s.Q.UpsertRouteStat(ctx, db.UpsertRouteStatParams{
		RouteID: pgUUID(r.RouteID), BucketStart: ts(r.Minute), StatusCode: int32(r.Status),
		Requests: r.Requests, CacheHits: r.CacheHits, LatencyBuckets: r.Buckets[:],
	})
}

func (s PGStore) TouchKeys(ctx context.Context, ids []string, at []time.Time) error {
	p := db.TouchAPIKeysParams{}
	for i, id := range ids {
		p.Ids = append(p.Ids, pgUUID(id))
		p.Times = append(p.Times, ts(at[i]))
	}
	return s.Q.TouchAPIKeys(ctx, p)
}

func (s PGStore) DeleteLogsBefore(ctx context.Context, t time.Time) (int64, error) {
	return s.Q.DeleteOldRequestLogs(ctx, ts(t))
}
