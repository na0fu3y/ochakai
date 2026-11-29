package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/na0fu3y/ochakai/internal/domain"
	"github.com/na0fu3y/ochakai/internal/testdb"
)

// TestPostgresBlobsHoldAFileIntegration pins decision 0156: with no
// bucket, a file's bytes live in PostgreSQL, read back as written, and
// leave with the sweep once nothing references them — the same promise
// the GCS store keeps.
func TestPostgresBlobsHoldAFileIntegration(t *testing.T) {
	dbURL := testdb.URL(t)
	lockLiveAttachments(t, dbURL)
	ctx := context.Background()
	s, err := New(ctx, dbURL, false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.UseBlobStore(s.PostgresBlobs())
	if err := s.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	path := testdb.Unique(t, "it-pgblob") + "/attesters/eq.py"
	data := []byte("def attest(receipt):\n    return receipt['rows'] > 0\n")
	actor := domain.Actor{Kind: domain.ActorHuman, Name: "test"}

	f, _, err := s.PutFile(ctx, path, "text/plain", data, actor)
	if err != nil {
		t.Fatal(err)
	}
	_, got, err := s.GetFile(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Errorf("read back %q, want %q", got, data)
	}

	count := func() int {
		t.Helper()
		var n int
		if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM blob_bytes WHERE sha256 = $1`, f.SHA256).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count() != 1 {
		t.Fatal("the bytes are not in blob_bytes")
	}
	// Nothing references the hash once the object and its history are
	// gone, and the sweep takes the bytes with the ledger row.
	for _, q := range []string{
		`DELETE FROM object WHERE path = $1`,
		`DELETE FROM knowledge_revision WHERE path = $1`,
	} {
		if _, err := s.pool.Exec(ctx, q, path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SweepBlobs(ctx); err != nil {
		t.Fatal(err)
	}
	if count() != 0 {
		t.Error("the sweep left the bytes behind")
	}
}

// TestPostgresBlobsLeaveWhoeverSweepsIntegration pins the half of the
// sweep that does not read the ledger: bytes this database holds that no
// ledger row names any more are taken by the next sweep, whichever blob
// store the sweeping Store was given.
//
// The first case is how the test above used to fail in a full run: the
// service and REST test packages share this database and sweep it
// through Stores wired to in-memory fakes, and a sweep landing between
// the deletes above and the test's own sweep took the ledger row and
// asked its fake to delete the bytes — which were here, in blob_bytes,
// where nothing named them again. Production wires one blob store per
// database, but a write that fails after its upload strands its bytes
// the same way, with no ledger row ever written (the second case).
func TestPostgresBlobsLeaveWhoeverSweepsIntegration(t *testing.T) {
	dbURL := testdb.URL(t)
	lockLiveAttachments(t, dbURL)
	ctx := context.Background()
	open := func() *Store {
		s, err := New(ctx, dbURL, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		return s
	}
	pg := open()
	pg.UseBlobStore(pg.PostgresBlobs())
	if err := pg.Migrate(ctx, 0); err != nil {
		t.Fatal(err)
	}
	other := open()
	other.UseBlobStore(newFakeBlobStore())

	held := func(sha string) bool {
		t.Helper()
		var n int
		if err := pg.pool.QueryRow(ctx, `SELECT count(*) FROM blob_bytes WHERE sha256 = $1`, sha).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n == 1
	}

	t.Run("a ledger row swept by another blob store", func(t *testing.T) {
		path := testdb.Unique(t, "it-pgblob-other") + "/data.csv"
		data := []byte("a,b\n" + path + "\n") // unique bytes, so a unique hash
		f, _, err := pg.PutFile(ctx, path, "text/csv", data, domain.Actor{Kind: domain.ActorHuman, Name: "test"})
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			`DELETE FROM object WHERE path = $1`,
			`DELETE FROM knowledge_revision WHERE path = $1`,
		} {
			if _, err := pg.pool.Exec(ctx, q, path); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := other.SweepBlobs(ctx); err != nil {
			t.Fatal(err)
		}
		if held(f.SHA256) {
			t.Error("a sweep through another blob store took the ledger row and left the bytes it named")
		}
	})

	t.Run("bytes no ledger row ever named", func(t *testing.T) {
		sum := sha256.Sum256([]byte(testdb.Unique(t, "it-pgblob-orphan")))
		sha := hex.EncodeToString(sum[:])
		if _, err := pg.pool.Exec(ctx, `INSERT INTO blob_bytes (sha256, bytes) VALUES ($1, 'x')`, sha); err != nil {
			t.Fatal(err)
		}
		if _, err := pg.SweepBlobs(ctx); err != nil {
			t.Fatal(err)
		}
		if held(sha) {
			t.Error("the sweep left bytes that no ledger row names")
		}
	})
}
