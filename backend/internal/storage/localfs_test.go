package storage

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestLocalFSSaveOpenDelete(t *testing.T) {
	backend := NewLocalFS(t.TempDir())
	stored, err := backend.Save(context.Background(), Object{Path: "2026/06/14/cat.png"}, strings.NewReader("image"))
	if err != nil {
		t.Fatal(err)
	}
	reader, info, err := backend.Open(context.Background(), stored.Path)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "image" || info.Size != 5 {
		t.Fatalf("got body=%q size=%d", body, info.Size)
	}
	if err := backend.Delete(context.Background(), stored.Path); err != nil {
		t.Fatal(err)
	}
}

func TestLocalFSRejectsTraversal(t *testing.T) {
	backend := NewLocalFS(t.TempDir())
	if _, err := backend.Save(context.Background(), Object{Path: "../escape.png"}, strings.NewReader("x")); err == nil {
		t.Fatal("expected traversal save to fail")
	}
}
