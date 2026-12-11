package store

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestGOBStore_SaveAndSearchChunks(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index.gob")

	store := NewGOBStore(indexPath)
	ctx := context.Background()

	// Create test chunks with vectors
	chunks := []Chunk{
		{
			ID:        "chunk1",
			FilePath:  "test.go",
			StartLine: 1,
			EndLine:   10,
			Content:   "func main() {}",
			Vector:    []float32{1.0, 0.0, 0.0},
			Hash:      "abc123",
			UpdatedAt: time.Now(),
		},
		{
			ID:        "chunk2",
			FilePath:  "test.go",
			StartLine: 11,
			EndLine:   20,
			Content:   "func helper() {}",
			Vector:    []float32{0.0, 1.0, 0.0},
			Hash:      "def456",
			UpdatedAt: time.Now(),
		},
	}

	// Save chunks
	err := store.SaveChunks(ctx, chunks)
	if err != nil {
		t.Fatalf("failed to save chunks: %v", err)
	}

	// Search with a query vector similar to first chunk
	queryVector := []float32{0.9, 0.1, 0.0}
	results, err := store.Search(ctx, queryVector, 10, SearchOptions{})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}

	if len(results) != 2 {
		t.Errorf("expected 2 results, got %d", len(results))
	}

	// First result should be chunk1 (most similar)
	if results[0].Chunk.ID != "chunk1" {
		t.Errorf("expected chunk1 as first result, got %s", results[0].Chunk.ID)
	}
}

func TestGOBStore_DeleteByFile(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index.gob")

	store := NewGOBStore(indexPath)
	ctx := context.Background()

	// Save document metadata
	doc := Document{
		Path:     "test.go",
		Hash:     "abc123",
		ModTime:  time.Now(),
		ChunkIDs: []string{"chunk1", "chunk2"},
	}
	err := store.SaveDocument(ctx, doc)
	if err != nil {
		t.Fatalf("failed to save document: %v", err)
	}

	// Save chunks
	chunks := []Chunk{
		{ID: "chunk1", FilePath: "test.go", Vector: []float32{1.0, 0.0}},
		{ID: "chunk2", FilePath: "test.go", Vector: []float32{0.0, 1.0}},
	}
	err = store.SaveChunks(ctx, chunks)
	if err != nil {
		t.Fatalf("failed to save chunks: %v", err)
	}

	// Delete by file
	err = store.DeleteByFile(ctx, "test.go")
	if err != nil {
		t.Fatalf("failed to delete by file: %v", err)
	}

	// Search should return no results
	results, err := store.Search(ctx, []float32{1.0, 0.0}, 10, SearchOptions{})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}

	if len(results) != 0 {
		t.Errorf("expected 0 results after delete, got %d", len(results))
	}
}

func TestGOBStore_PersistAndLoad(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index.gob")

	// Create and populate store
	store1 := NewGOBStore(indexPath)
	ctx := context.Background()

	chunks := []Chunk{
		{ID: "chunk1", FilePath: "test.go", Content: "test content", Vector: []float32{1.0, 0.0}},
	}
	err := store1.SaveChunks(ctx, chunks)
	if err != nil {
		t.Fatalf("failed to save chunks: %v", err)
	}

	doc := Document{Path: "test.go", Hash: "abc", ChunkIDs: []string{"chunk1"}}
	err = store1.SaveDocument(ctx, doc)
	if err != nil {
		t.Fatalf("failed to save document: %v", err)
	}

	// Persist to disk
	err = store1.Persist(ctx)
	if err != nil {
		t.Fatalf("failed to persist: %v", err)
	}

	// Create new store and load
	store2 := NewGOBStore(indexPath)
	err = store2.Load(ctx)
	if err != nil {
		t.Fatalf("failed to load: %v", err)
	}

	// Verify data is loaded
	results, err := store2.Search(ctx, []float32{1.0, 0.0}, 10, SearchOptions{})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}

	if len(results) != 1 {
		t.Errorf("expected 1 result, got %d", len(results))
	}

	if results[0].Chunk.Content != "test content" {
		t.Errorf("expected content 'test content', got '%s'", results[0].Chunk.Content)
	}
}

func TestGOBStore_PersistCreatesMissingParentDir(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "missing", ".grepai", "index.gob")

	s := NewGOBStore(indexPath)
	if err := s.Persist(context.Background()); err != nil {
		t.Fatalf("Persist failed: %v", err)
	}

	if _, err := os.Stat(indexPath); err != nil {
		t.Fatalf("expected persisted index file at %s: %v", indexPath, err)
	}
}

func TestGOBStore_ListDocuments(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index.gob")

	store := NewGOBStore(indexPath)
	ctx := context.Background()

	// Save multiple documents
	docs := []Document{
		{Path: "file1.go", Hash: "a"},
		{Path: "file2.go", Hash: "b"},
		{Path: "file3.go", Hash: "c"},
	}

	for _, doc := range docs {
		err := store.SaveDocument(ctx, doc)
		if err != nil {
			t.Fatalf("failed to save document: %v", err)
		}
	}

	// List documents
	paths, err := store.ListDocuments(ctx)
	if err != nil {
		t.Fatalf("failed to list documents: %v", err)
	}

	if len(paths) != 3 {
		t.Errorf("expected 3 documents, got %d", len(paths))
	}
}

func TestCosineSimilarity(t *testing.T) {
	tests := []struct {
		name     string
		a        []float32
		b        []float32
		expected float32
	}{
		{
			name:     "identical vectors",
			a:        []float32{1.0, 0.0, 0.0},
			b:        []float32{1.0, 0.0, 0.0},
			expected: 1.0,
		},
		{
			name:     "orthogonal vectors",
			a:        []float32{1.0, 0.0, 0.0},
			b:        []float32{0.0, 1.0, 0.0},
			expected: 0.0,
		},
		{
			name:     "opposite vectors",
			a:        []float32{1.0, 0.0, 0.0},
			b:        []float32{-1.0, 0.0, 0.0},
			expected: -1.0,
		},
		{
			name:     "different lengths",
			a:        []float32{1.0, 0.0},
			b:        []float32{1.0, 0.0, 0.0},
			expected: 0.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := cosineSimilarity(tt.a, tt.b)
			if abs(result-tt.expected) > 0.0001 {
				t.Errorf("expected %f, got %f", tt.expected, result)
			}
		})
	}
}

func abs(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

func TestGOBStore_GetStats(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index.gob")

	store := NewGOBStore(indexPath)
	ctx := context.Background()

	// Add some test data
	chunks := []Chunk{
		{ID: "1", FilePath: "file1.go", Content: "test1", UpdatedAt: time.Now()},
		{ID: "2", FilePath: "file1.go", Content: "test2", UpdatedAt: time.Now()},
		{ID: "3", FilePath: "file2.go", Content: "test3", UpdatedAt: time.Now()},
	}
	err := store.SaveChunks(ctx, chunks)
	if err != nil {
		t.Fatalf("failed to save chunks: %v", err)
	}

	err = store.SaveDocument(ctx, Document{Path: "file1.go", ChunkIDs: []string{"1", "2"}})
	if err != nil {
		t.Fatalf("failed to save document: %v", err)
	}
	err = store.SaveDocument(ctx, Document{Path: "file2.go", ChunkIDs: []string{"3"}})
	if err != nil {
		t.Fatalf("failed to save document: %v", err)
	}

	stats, err := store.GetStats(ctx)
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}

	if stats.TotalFiles != 2 {
		t.Errorf("expected 2 files, got %d", stats.TotalFiles)
	}
	if stats.TotalChunks != 3 {
		t.Errorf("expected 3 chunks, got %d", stats.TotalChunks)
	}
}

func TestGOBStore_ListFilesWithStats(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index.gob")

	store := NewGOBStore(indexPath)
	ctx := context.Background()

	err := store.SaveDocument(ctx, Document{Path: "a.go", ChunkIDs: []string{"1", "2"}})
	if err != nil {
		t.Fatalf("failed to save document: %v", err)
	}
	err = store.SaveDocument(ctx, Document{Path: "b.go", ChunkIDs: []string{"3"}})
	if err != nil {
		t.Fatalf("failed to save document: %v", err)
	}

	files, err := store.ListFilesWithStats(ctx)
	if err != nil {
		t.Fatalf("ListFilesWithStats failed: %v", err)
	}

	if len(files) != 2 {
		t.Errorf("expected 2 files, got %d", len(files))
	}

	// Check chunk counts
	for _, f := range files {
		if f.Path == "a.go" && f.ChunkCount != 2 {
			t.Errorf("expected 2 chunks for a.go, got %d", f.ChunkCount)
		}
		if f.Path == "b.go" && f.ChunkCount != 1 {
			t.Errorf("expected 1 chunk for b.go, got %d", f.ChunkCount)
		}
	}
}

func TestGOBStore_GetChunksForFile(t *testing.T) {
	tmpDir := t.TempDir()
	indexPath := filepath.Join(tmpDir, "index.gob")

	store := NewGOBStore(indexPath)
	ctx := context.Background()

	chunks := []Chunk{
		{ID: "1", FilePath: "file.go", StartLine: 1, EndLine: 10, Content: "chunk1"},
		{ID: "2", FilePath: "file.go", StartLine: 11, EndLine: 20, Content: "chunk2"},
	}
	err := store.SaveChunks(ctx, chunks)
	if err != nil {
		t.Fatalf("failed to save chunks: %v", err)
	}

	err = store.SaveDocument(ctx, Document{Path: "file.go", ChunkIDs: []string{"1", "2"}})
	if err != nil {
		t.Fatalf("failed to save document: %v", err)
	}

	result, err := store.GetChunksForFile(ctx, "file.go")
	if err != nil {
		t.Fatalf("GetChunksForFile failed: %v", err)
	}

	if len(result) != 2 {
		t.Errorf("expected 2 chunks, got %d", len(result))
	}

	// Test non-existent file
	result, err = store.GetChunksForFile(ctx, "nonexistent.go")
	if err != nil {
		t.Fatalf("GetChunksForFile failed: %v", err)
	}
	if result != nil {
		t.Error("expected nil for non-existent file")
	}
}

func TestGOBStore_LookupByContentHash(t *testing.T) {
	indexPath := filepath.Join(t.TempDir(), "index.gob")
	store := NewGOBStore(indexPath)
	ctx := context.Background()

	// Add chunks with content hashes
	store.SaveChunks(ctx, []Chunk{
		{
			ID:          "chunk-1",
			FilePath:    "main.go",
			Content:     "func main() {}",
			Vector:      []float32{0.1, 0.2, 0.3},
			ContentHash: "abc123",
		},
	})

	// Lookup existing hash
	vec, found, err := store.LookupByContentHash(ctx, "abc123", "")
	if err != nil {
		t.Fatalf("LookupByContentHash failed: %v", err)
	}
	if !found {
		t.Fatal("Expected to find chunk by content hash")
	}
	if len(vec) != 3 || vec[0] != 0.1 {
		t.Errorf("Unexpected vector: %v", vec)
	}

	// Lookup non-existent hash
	_, found, err = store.LookupByContentHash(ctx, "nonexistent", "")
	if err != nil {
		t.Fatalf("LookupByContentHash failed: %v", err)
	}
	if found {
		t.Fatal("Expected not found for non-existent hash")
	}
}

// The content hash ignores the "File:" header that is embedded with the body:
// a vector embedded under another path must not be reused (issue #366).
func TestGOBStore_LookupByContentHashMatchesContentPrefix(t *testing.T) {
	ctx := context.Background()
	store := NewGOBStore(filepath.Join(t.TempDir(), "index.gob"))
	if err := store.SaveChunks(ctx, []Chunk{
		{ID: "a.go_0", FilePath: "a.go", Content: "File: a.go\n\nfunc f() {}", Vector: []float32{1, 0, 0}, ContentHash: "same-body"},
		{ID: "b.go_0", FilePath: "b.go", Content: "File: b.go\n\nfunc f() {}", Vector: []float32{0, 1, 0}, ContentHash: "same-body"},
	}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		prefix string
		want   []float32
	}{
		{"File: a.go\n\n", []float32{1, 0, 0}},
		{"File: b.go\n\n", []float32{0, 1, 0}},
		{"File: renamed.go\n\n", nil},
	} {
		vec, found, err := store.LookupByContentHash(ctx, "same-body", tc.prefix)
		if err != nil {
			t.Fatal(err)
		}
		if found != (tc.want != nil) || !reflect.DeepEqual(vec, tc.want) {
			t.Fatalf("prefix %q: got %v, %v; want %v", tc.prefix, vec, found, tc.want)
		}
	}
}

func TestGOBStore_LookupByContentHashesMatchesContentPrefix(t *testing.T) {
	ctx := context.Background()
	store := NewGOBStore(filepath.Join(t.TempDir(), "index.gob"))
	if err := store.SaveChunks(ctx, []Chunk{
		{ID: "a.go_0", FilePath: "a.go", Content: "File: a.go\n\nfunc f() {}", Vector: []float32{1, 0, 0}, ContentHash: "same-body"},
		{ID: "b.go_0", FilePath: "b.go", Content: "File: b.go\n\nfunc f() {}", Vector: []float32{0, 1, 0}, ContentHash: "same-body"},
	}); err != nil {
		t.Fatal(err)
	}

	want := map[CacheKey][]float32{
		{ContentHash: "same-body", ContentPrefix: "File: a.go\n\n"}: {1, 0, 0},
		{ContentHash: "same-body", ContentPrefix: "File: b.go\n\n"}: {0, 1, 0},
	}
	// Every assignment order must give the same answer: the hash index keeps
	// only one of the chunks sharing a hash.
	for _, keys := range [][]CacheKey{
		{
			{ContentHash: "same-body", ContentPrefix: "File: a.go\n\n"},
			{ContentHash: "same-body", ContentPrefix: "File: b.go\n\n"},
			{ContentHash: "same-body", ContentPrefix: "File: renamed.go\n\n"},
			{ContentHash: "other-body", ContentPrefix: "File: a.go\n\n"},
		},
		{
			{ContentHash: "same-body", ContentPrefix: "File: renamed.go\n\n"},
			{ContentHash: "same-body", ContentPrefix: "File: b.go\n\n"},
			{ContentHash: "other-body", ContentPrefix: "File: a.go\n\n"},
			{ContentHash: "same-body", ContentPrefix: "File: a.go\n\n"},
		},
	} {
		got, err := store.LookupByContentHashes(ctx, keys)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("lookup %v: got %v, want %v", keys, got, want)
		}
	}
}

func TestGOBStore_FileLocking(t *testing.T) {
	indexPath := filepath.Join(t.TempDir(), "index.gob")
	ctx := context.Background()

	// Create and populate a store
	s1 := NewGOBStore(indexPath)
	s1.SaveChunks(ctx, []Chunk{
		{ID: "c1", FilePath: "a.go", Content: "hello", Vector: []float32{1, 2, 3}},
	})
	if err := s1.Persist(ctx); err != nil {
		t.Fatalf("Persist failed: %v", err)
	}

	// Verify lock file was created
	lockPath := indexPath + ".lock"
	if _, err := os.Stat(lockPath); os.IsNotExist(err) {
		t.Fatal("Expected lock file to be created")
	}

	// Load from another store instance (simulates concurrent access)
	s2 := NewGOBStore(indexPath)
	if err := s2.Load(ctx); err != nil {
		t.Fatalf("Load failed: %v", err)
	}

	chunks, err := s2.GetAllChunks(ctx)
	if err != nil {
		t.Fatalf("GetAllChunks failed: %v", err)
	}
	if len(chunks) != 1 {
		t.Fatalf("Expected 1 chunk, got %d", len(chunks))
	}
	if chunks[0].ID != "c1" {
		t.Errorf("Expected chunk ID c1, got %s", chunks[0].ID)
	}
}

func TestGOBStore_PersistIsAtomic(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("rename-over-open-file semantics are POSIX; Windows refuses to replace a file with an open handle")
	}
	indexPath := filepath.Join(t.TempDir(), "index.gob")
	ctx := context.Background()

	s1 := NewGOBStore(indexPath)
	if err := s1.SaveChunks(ctx, []Chunk{
		{ID: "c1", FilePath: "a.go", Content: "first", Vector: []float32{1, 0}},
	}); err != nil {
		t.Fatalf("SaveChunks: %v", err)
	}
	if err := s1.SaveDocument(ctx, Document{Path: "a.go", Hash: "h1", ChunkIDs: []string{"c1"}}); err != nil {
		t.Fatalf("SaveDocument: %v", err)
	}
	if err := s1.Persist(ctx); err != nil {
		t.Fatalf("Persist: %v", err)
	}

	// Hold an open read handle across a second persist. Atomic rename keeps the
	// previous inode alive for the retained descriptor (POSIX). Truncate-in-place
	// would rewrite the same inode and the open handle would see new bytes.
	f, err := os.Open(indexPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer f.Close()

	before := make([]byte, 64)
	nBefore, _ := f.Read(before)
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatalf("Seek: %v", err)
	}

	if err := s1.SaveChunks(ctx, []Chunk{
		{ID: "c2", FilePath: "b.go", Content: "second-longer-content-to-change-bytes", Vector: []float32{0, 1}},
	}); err != nil {
		t.Fatalf("SaveChunks2: %v", err)
	}
	if err := s1.Persist(ctx); err != nil {
		t.Fatalf("Persist2: %v", err)
	}

	afterOpen := make([]byte, 64)
	nAfterOpen, _ := f.Read(afterOpen)
	if nBefore != nAfterOpen || string(before[:nBefore]) != string(afterOpen[:nAfterOpen]) {
		t.Fatalf("open handle saw rewritten inode — Persist is not atomic")
	}

	// Fresh open sees the new snapshot.
	s2 := NewGOBStore(indexPath)
	if err := s2.Load(ctx); err != nil {
		t.Fatalf("Load: %v", err)
	}
	chunks, err := s2.GetAllChunks(ctx)
	if err != nil {
		t.Fatalf("GetAllChunks: %v", err)
	}
	if len(chunks) < 2 {
		t.Fatalf("expected >=2 chunks after second persist, got %d", len(chunks))
	}

	// No temp leftovers.
	entries, err := os.ReadDir(filepath.Dir(indexPath))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Fatalf("leftover temp file: %s", e.Name())
		}
	}
}

func TestGOBStore_LoadRecoversCorruptIndex(t *testing.T) {
	indexPath := filepath.Join(t.TempDir(), "index.gob")
	ctx := context.Background()

	// Truncated / garbage file — classic unexpected EOF case.
	if err := os.WriteFile(indexPath, []byte{0x01, 0x02, 0x03}, 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	s := NewGOBStore(indexPath)
	if err := s.Load(ctx); err != nil {
		t.Fatalf("Load should recover, got: %v", err)
	}
	docs, numChunks := s.Stats()
	if docs != 0 || numChunks != 0 {
		t.Fatalf("expected empty store after recovery, got docs=%d chunks=%d", docs, numChunks)
	}
	if _, err := os.Stat(indexPath); !os.IsNotExist(err) {
		t.Fatalf("corrupt index should be quarantined away from %s", indexPath)
	}
	if _, err := os.Stat(indexPath + ".corrupt"); err != nil {
		t.Fatalf("expected quarantine file: %v", err)
	}

	// Rebuild path still works.
	if err := s.SaveChunks(ctx, []Chunk{
		{ID: "c1", FilePath: "a.go", Content: "ok", Vector: []float32{1}},
	}); err != nil {
		t.Fatalf("SaveChunks: %v", err)
	}
	if err := s.Persist(ctx); err != nil {
		t.Fatalf("Persist: %v", err)
	}
	s2 := NewGOBStore(indexPath)
	if err := s2.Load(ctx); err != nil {
		t.Fatalf("Load after rebuild: %v", err)
	}
}

func TestGOBStore_LoadRecoversZeroByteIndex(t *testing.T) {
	indexPath := filepath.Join(t.TempDir(), "index.gob")
	ctx := context.Background()
	if err := os.WriteFile(indexPath, nil, 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	s := NewGOBStore(indexPath)
	if err := s.Load(ctx); err != nil {
		t.Fatalf("Load zero-byte: %v", err)
	}
}
