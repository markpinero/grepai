package indexer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yoanbernabeu/grepai/embedder"
	"github.com/yoanbernabeu/grepai/store"
)

// countBatchEmbedder records how many chunk texts it actually embedded.
type countBatchEmbedder struct {
	mockBatchEmbedder
	embedded int
}

func (c *countBatchEmbedder) EmbedBatches(ctx context.Context, batches []embedder.Batch, progress embedder.BatchProgress) ([]embedder.BatchResult, error) {
	for _, batch := range batches {
		c.embedded += batch.Size()
	}
	return c.mockBatchEmbedder.EmbedBatches(ctx, batches, progress)
}

// A vector is computed from "File: <path>\n\n" + body, so reusing it for the
// same body under another path would keep the old path in the embedding
// (issue #366): a copied or renamed file must be embedded afresh.
func TestIndexAll_DoesNotReuseVectorsEmbeddedUnderAnotherPath(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	vectorStore := store.NewGOBStore(filepath.Join(root, "index.gob"))
	emb := &countBatchEmbedder{}
	newTestIndexer := func() *Indexer {
		ignore, err := NewIgnoreMatcher(root, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		return NewIndexer(root, vectorStore, emb, NewChunker(256, 20), NewScanner(root, ignore), time.Time{})
	}

	const body = "package main\n\nfunc shared() { println(\"same body\") }\n"
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := newTestIndexer().IndexAll(ctx); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "b.go"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	emb.embedded = 0
	stats, err := newTestIndexer().IndexAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.ChunksCreated == 0 {
		t.Fatal("b.go produced no chunks")
	}
	if emb.embedded != stats.ChunksCreated {
		t.Fatalf("embedded %d of %d chunks for b.go, want all of them: a vector embedded under a.go must not be reused", emb.embedded, stats.ChunksCreated)
	}
}

// A chunk whose embedded text has no "File:" header cannot be attributed to a
// path, so the cache must be skipped for it instead of matching any stored
// chunk with the same body.
func TestLookupCachedVectors_RequiresFileHeader(t *testing.T) {
	ctx := context.Background()
	vectorStore := store.NewGOBStore(filepath.Join(t.TempDir(), "index.gob"))
	if err := vectorStore.SaveChunks(ctx, []store.Chunk{
		{ID: "a.go_0", FilePath: "a.go", Content: "File: a.go\n\nbody", Vector: []float32{1, 0, 0}, ContentHash: "body-hash"},
	}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		chunk ChunkInfo
		hits  int
	}{
		{"same header", ChunkInfo{FilePath: "a.go", EmbedContent: "File: a.go\n\nbody", ContentHash: "body-hash"}, 1},
		{"other path", ChunkInfo{FilePath: "b.go", EmbedContent: "File: b.go\n\nbody", ContentHash: "body-hash"}, 0},
		{"no header", ChunkInfo{FilePath: "a.go", EmbedContent: "body", ContentHash: "body-hash"}, 0},
		{"no hash", ChunkInfo{FilePath: "a.go", EmbedContent: "File: a.go\n\nbody"}, 0},
	} {
		if hits := len(lookupCachedVectors(ctx, vectorStore, []ChunkInfo{tc.chunk})); hits != tc.hits {
			t.Errorf("%s: %d cache hits, want %d", tc.name, hits, tc.hits)
		}
	}
}
