package auditarchive

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ErrImmutable is returned when an archive object already exists. An audit
// export must never be overwritten: WORM means write-once, and the digest in
// the manifest is the proof that the bytes did not change afterwards.
var ErrImmutable = errors.New("auditarchive: object already exists and cannot be overwritten")

type manifestEntry struct {
	Name           string    `json:"name"`
	URI            string    `json:"uri"`
	SHA256         string    `json:"sha256"`
	Size           int       `json:"size"`
	MediaType      string    `json:"media_type"`
	WORMLocked     bool      `json:"worm_locked"`
	RetentionUntil time.Time `json:"retention_until"`
	CreatedAt      time.Time `json:"created_at"`
}

// FileStore is a durable WORM store: one file per export, read-only once
// written, with an append-only JSONL manifest that records digest, size and
// retention. A restart re-reads the manifest instead of forgetting what was
// archived, which the in-memory store could not do.
type FileStore struct {
	dir       string
	retention time.Duration
	mu        sync.Mutex
}

func NewFileStore(dir string, retention time.Duration) (*FileStore, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, fmt.Errorf("auditarchive: archive directory is required")
	}
	if retention <= 0 {
		retention = 365 * 24 * time.Hour
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("auditarchive: create %s: %w", dir, err)
	}
	return &FileStore{dir: dir, retention: retention}, nil
}

func (s *FileStore) Put(_ context.Context, name string, data []byte, mediaType string, worm bool) (Artifact, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") {
		return Artifact{}, fmt.Errorf("auditarchive: invalid object name %q", name)
	}
	digest := sha256.Sum256(data)
	sha := hex.EncodeToString(digest[:])
	path := filepath.Join(s.dir, name)

	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(path); err == nil {
		return Artifact{}, ErrImmutable
	} else if !errors.Is(err, os.ErrNotExist) {
		return Artifact{}, err
	}
	tmp, err := os.CreateTemp(s.dir, ".upload-*")
	if err != nil {
		return Artifact{}, err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return Artifact{}, err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return Artifact{}, err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return Artifact{}, err
	}
	if worm {
		// Best effort on read-only: Windows enforces the attribute, POSIX the
		// permission bits. The digest check below is the real control.
		_ = os.Chmod(path, 0o444)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	entry := manifestEntry{
		Name: name, URI: "file://" + filepath.ToSlash(abs), SHA256: sha, Size: len(data),
		MediaType: mediaType, WORMLocked: worm, CreatedAt: time.Now().UTC(),
		RetentionUntil: time.Now().UTC().Add(s.retention),
	}
	if err := s.appendManifest(entry); err != nil {
		return Artifact{}, err
	}
	return Artifact{URI: entry.URI, SHA256: sha, Size: len(data), MediaType: mediaType, WORMLocked: worm}, nil
}

// Verify recomputes the digest and compares it with the manifest. It is the
// evidence that an archived export has not been altered after the fact.
func (s *FileStore) Verify(name string) (manifestEntry, error) {
	want, err := s.lookup(name)
	if err != nil {
		return manifestEntry{}, err
	}
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		return manifestEntry{}, err
	}
	digest := sha256.Sum256(data)
	if got := hex.EncodeToString(digest[:]); got != want.SHA256 {
		return want, fmt.Errorf("auditarchive: digest mismatch for %s: got %s want %s", name, got, want.SHA256)
	}
	return want, nil
}

func (s *FileStore) appendManifest(entry manifestEntry) error {
	f, err := os.OpenFile(filepath.Join(s.dir, "manifest.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(raw, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

func (s *FileStore) lookup(name string) (manifestEntry, error) {
	f, err := os.Open(filepath.Join(s.dir, "manifest.jsonl"))
	if err != nil {
		return manifestEntry{}, err
	}
	defer f.Close()
	var found manifestEntry
	ok := false
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		var entry manifestEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			continue
		}
		if entry.Name == name {
			found = entry
			ok = true
		}
	}
	if err := scanner.Err(); err != nil {
		return manifestEntry{}, err
	}
	if !ok {
		return manifestEntry{}, fmt.Errorf("auditarchive: %s is not in the manifest", name)
	}
	return found, nil
}
