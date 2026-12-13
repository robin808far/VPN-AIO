package store

import (
	"context"
	"errors"
	"testing"
)

func TestUnavailableSQLiteFailsClosed(t *testing.T) {
	if NativeAvailable() {
		t.Skip("native sqlite is covered by integration tests")
	}
	_, err := Open(context.Background(), t.TempDir())
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("CGO stub must not look like persistent DB: %v", err)
	}
}

func TestOpenRejectsRelativeDirectory(t *testing.T) {
	if _, err := Open(context.Background(), "../state"); err == nil {
		t.Fatal("relative state path admitted")
	}
}
