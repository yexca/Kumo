package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type LocalFS struct {
	root string
}

func NewLocalFS(root string) *LocalFS {
	return &LocalFS{root: root}
}

func (s *LocalFS) Name() string {
	return "localfs"
}

func (s *LocalFS) Save(ctx context.Context, object Object, r io.Reader) (StoredObject, error) {
	target, err := s.resolve(object.Path)
	if err != nil {
		return StoredObject{}, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return StoredObject{}, fmt.Errorf("create object directory: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(target), ".upload-*")
	if err != nil {
		return StoredObject{}, fmt.Errorf("create storage temp file: %w", err)
	}
	tmpPath := tmp.Name()
	removeTmp := true
	defer func() {
		if removeTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	written, err := copyWithContext(ctx, tmp, r)
	closeErr := tmp.Close()
	if err != nil {
		return StoredObject{}, fmt.Errorf("write object: %w", err)
	}
	if closeErr != nil {
		return StoredObject{}, fmt.Errorf("close object temp file: %w", closeErr)
	}
	if err := os.Rename(tmpPath, target); err != nil {
		return StoredObject{}, fmt.Errorf("commit object: %w", err)
	}
	removeTmp = false
	return StoredObject{Path: filepath.ToSlash(object.Path), Size: written}, nil
}

func (s *LocalFS) Open(ctx context.Context, path string) (io.ReadCloser, ObjectInfo, error) {
	target, err := s.resolve(path)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	if err := ctx.Err(); err != nil {
		return nil, ObjectInfo{}, err
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, ObjectInfo{}, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, ObjectInfo{}, err
	}
	return f, ObjectInfo{Size: info.Size()}, nil
}

func (s *LocalFS) Delete(ctx context.Context, path string) error {
	target, err := s.resolve(path)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func (s *LocalFS) resolve(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("storage path cannot be empty")
	}
	cleanRoot, err := filepath.Abs(s.root)
	if err != nil {
		return "", fmt.Errorf("resolve storage root: %w", err)
	}
	cleanPath := filepath.Clean(filepath.FromSlash(path))
	if filepath.IsAbs(cleanPath) || cleanPath == "." || strings.HasPrefix(cleanPath, ".."+string(filepath.Separator)) || cleanPath == ".." {
		return "", errors.New("invalid storage path")
	}
	target := filepath.Join(cleanRoot, cleanPath)
	rel, err := filepath.Rel(cleanRoot, target)
	if err != nil {
		return "", fmt.Errorf("resolve storage path: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("storage path escapes root")
	}
	return target, nil
}

func copyWithContext(ctx context.Context, w io.Writer, r io.Reader) (int64, error) {
	buf := make([]byte, 32*1024)
	var written int64
	for {
		if err := ctx.Err(); err != nil {
			return written, err
		}
		nr, er := r.Read(buf)
		if nr > 0 {
			nw, ew := w.Write(buf[:nr])
			if nw > 0 {
				written += int64(nw)
			}
			if ew != nil {
				return written, ew
			}
			if nr != nw {
				return written, io.ErrShortWrite
			}
		}
		if er != nil {
			if errors.Is(er, io.EOF) {
				return written, nil
			}
			return written, er
		}
	}
}
