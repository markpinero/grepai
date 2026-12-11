package indexer

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yoanbernabeu/grepai/embedder"
	"github.com/yoanbernabeu/grepai/store"
)

// failingBatchEmbedder fails every EmbedBatches call when fail is set.
type failingBatchEmbedder struct {
	mockBatchEmbedder
	fail bool
}

func (f *failingBatchEmbedder) EmbedBatches(ctx context.Context, batches []embedder.Batch, progress embedder.BatchProgress) ([]embedder.BatchResult, error) {
	if f.fail {
		return nil, errors.New("embedder unavailable")
	}
	return f.mockBatchEmbedder.EmbedBatches(ctx, batches, progress)
}

func writeManyFuncs(t *testing.T, root, last string) {
	t.Helper()
	var b strings.Builder
	b.WriteString("package main\n\n")
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, "func f%d() int { return %d }\n\n", i, i)
	}
	b.WriteString(last)
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestIndexAllBatched_EmbedFailureKeepsPreviousChunks(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	vectorStore := store.NewGOBStore(filepath.Join(root, "index.gob"))
	emb := &failingBatchEmbedder{}
	newIndexer := func() *Indexer {
		ignore, err := NewIgnoreMatcher(root, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		return NewIndexer(root, vectorStore, emb, NewChunker(256, 20), NewScanner(root, ignore), time.Time{})
	}

	writeManyFuncs(t, root, "func last() {}\n")
	if _, err := newIndexer().IndexAll(ctx); err != nil {
		t.Fatal(err)
	}
	before, err := vectorStore.GetChunksForFile(ctx, "main.go")
	if err != nil || len(before) == 0 {
		t.Fatalf("GetChunksForFile: %d chunks, err %v", len(before), err)
	}

	writeManyFuncs(t, root, "func last() { println(\"changed\") }\n")
	emb.fail = true
	if _, err := newIndexer().IndexAll(ctx); err == nil {
		t.Fatal("expected an embedding error")
	}
	after, err := vectorStore.GetChunksForFile(ctx, "main.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("file has %d chunks after a failed re-index, want the previous %d", len(after), len(before))
	}
}
