package geosnapshot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	dirStoreFileMode = 0o640
	dirStoreDirMode  = 0o750
)

// DirStore keeps snapshot objects as files under one root directory.
// Object keys use slash separators. Local snapshots use an empty prefix, so
// each snapshot ID is a directory under that root.
type DirStore struct {
	root string
}

var _ DeleteStore = (*DirStore)(nil)

// NewDirStore opens an existing directory as a snapshot object store.
func NewDirStore(root string) (*DirStore, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, errors.New("snapshot directory is required")
	}
	if !filepath.IsAbs(root) {
		return nil, errors.New("snapshot directory must be an absolute path")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("open snapshot directory: %w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("snapshot directory must be a directory")
	}
	return &DirStore{root: filepath.Clean(root)}, nil
}

func (s *DirStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	path, err := s.resolve(key)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return file, nil
}

func (s *DirStore) List(_ context.Context, prefix string) ([]string, error) {
	prefix = strings.Trim(strings.TrimSpace(prefix), "/")
	keys := make([]string, 0)
	err := filepath.WalkDir(s.root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") {
			return nil
		}
		rel, err := filepath.Rel(s.root, path)
		if err != nil {
			return err
		}
		key := filepath.ToSlash(rel)
		if prefix != "" && key != prefix && !strings.HasPrefix(key, prefix+"/") {
			return nil
		}
		keys = append(keys, key)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("list snapshot directory: %w", err)
	}
	return keys, nil
}

func (s *DirStore) Put(_ context.Context, key string, body io.Reader, size int64, _ string) (SnapshotObject, error) {
	path, err := s.resolve(key)
	if err != nil {
		return SnapshotObject{}, err
	}
	if err := os.MkdirAll(filepath.Dir(path), dirStoreDirMode); err != nil {
		return SnapshotObject{}, fmt.Errorf("create snapshot directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".snapshot-*")
	if err != nil {
		return SnapshotObject{}, fmt.Errorf("create snapshot file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	written, copyErr := io.Copy(tmp, body)
	syncErr := tmp.Sync()
	closeErr := tmp.Close()
	if copyErr != nil {
		return SnapshotObject{}, fmt.Errorf("write snapshot file: %w", copyErr)
	}
	if syncErr != nil {
		return SnapshotObject{}, fmt.Errorf("sync snapshot file: %w", syncErr)
	}
	if closeErr != nil {
		return SnapshotObject{}, fmt.Errorf("close snapshot file: %w", closeErr)
	}
	if size >= 0 && written != size {
		return SnapshotObject{}, errors.New("incorrect object size")
	}
	if err := os.Chmod(tmpName, dirStoreFileMode); err != nil {
		return SnapshotObject{}, fmt.Errorf("set snapshot file mode: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return SnapshotObject{}, fmt.Errorf("publish snapshot file: %w", err)
	}
	return SnapshotObject{Key: key, Size: written}, nil
}

func (s *DirStore) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := s.resolve(key); err != nil {
		return err
	}
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Remove(filepath.FromSlash(strings.TrimSpace(key))); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (s *DirStore) resolve(key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "\\") {
		return "", errors.New("invalid snapshot object key")
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." {
			return "", errors.New("invalid snapshot object key")
		}
	}
	path := filepath.Join(s.root, filepath.FromSlash(key))
	rel, err := filepath.Rel(s.root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", errors.New("invalid snapshot object key")
	}
	return path, nil
}
