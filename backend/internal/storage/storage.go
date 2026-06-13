package storage

import (
	"context"
	"io"
)

type Object struct {
	Path string
}

type StoredObject struct {
	Path string
	Size int64
}

type ObjectInfo struct {
	Size int64
}

type Backend interface {
	Name() string
	Save(ctx context.Context, object Object, r io.Reader) (StoredObject, error)
	Open(ctx context.Context, path string) (io.ReadCloser, ObjectInfo, error)
	Delete(ctx context.Context, path string) error
}
