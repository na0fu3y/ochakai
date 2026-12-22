package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/na0fu3y/ochakai/internal/blob"
)

// PostgresBlobs keeps file bytes in the database, for a deployment that
// names no bucket (decision 0156). Same contract as blob.GCS: addressed
// by SHA-256, create-only, deleted only by the sweep once nothing
// references the hash.
func (s *Store) PostgresBlobs() blob.Store { return pgBlobs{s} }

type pgBlobs struct{ s *Store }

// blobTxKey carries the transaction a blob call belongs to. In the
// context rather than the signature, because blob.Store is also GCS's,
// and because Fallback may stand between the caller and this store.
type blobTxKey struct{}

// withBlobTx has the PostgreSQL blob store do its work on tx. The
// caller holds tx's connection already, and taking a second one for the
// bytes is what withTx says not to do.
func withBlobTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, blobTxKey{}, tx)
}

func (b pgBlobs) exec(ctx context.Context, sql string, args ...any) error {
	if tx, ok := ctx.Value(blobTxKey{}).(pgx.Tx); ok {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	}
	_, err := b.s.pool.Exec(ctx, sql, args...)
	return err
}

func (b pgBlobs) Put(ctx context.Context, sha256, _ string, data []byte) error {
	return b.exec(ctx,
		`INSERT INTO blob_bytes (sha256, bytes) VALUES ($1, $2) ON CONFLICT (sha256) DO NOTHING`, sha256, data)
}

func (b pgBlobs) Get(ctx context.Context, sha256 string) ([]byte, error) {
	var data []byte
	const q = `SELECT bytes FROM blob_bytes WHERE sha256 = $1`
	row := b.s.pool.QueryRow
	if tx, ok := ctx.Value(blobTxKey{}).(pgx.Tx); ok {
		row = tx.QueryRow
	}
	err := row(ctx, q, sha256).Scan(&data)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("postgres get %s: %w", sha256, blob.ErrNotFound)
	}
	return data, err
}

func (b pgBlobs) Delete(ctx context.Context, sha256 string) error {
	return b.exec(ctx, `DELETE FROM blob_bytes WHERE sha256 = $1`, sha256)
}
