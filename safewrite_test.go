package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// TestFinishCut checks the repair of a write that a power cut stopped while
// pictag copied the whole new version into the image.
func TestFinishCut(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo.jpg")
	write(t, path, "new versi") // cut off in the middle of the copy
	write(t, newPath(path), "new version")
	date := time.Date(1999, 1, 2, 12, 34, 0, 0, time.Local)
	if err := os.Chtimes(newPath(path), date, date); err != nil {
		t.Fatal(err)
	}

	found, err := finishCut(path)
	if !found || err != nil {
		t.Fatalf("finishCut = %v, %v", found, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new version" {
		t.Errorf("image = %q, want the new version", b)
	}
	if fi, _ := os.Stat(path); !fi.ModTime().Equal(date) {
		t.Errorf("date = %v, want %v", fi.ModTime(), date)
	}
	if exists(newPath(path)) {
		t.Error("new version not deleted")
	}
}

// TestFinishCutPartial checks that a partial new version, from a cut
// exiftool run, is deleted and the image is left as it is.
func TestFinishCutPartial(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo.jpg")
	write(t, path, "old version")
	write(t, tmpPath(path), "new ver")

	found, err := finishCut(path)
	if found || err != nil {
		t.Fatalf("finishCut = %v, %v", found, err)
	}
	if b, _ := os.ReadFile(path); string(b) != "old version" {
		t.Errorf("image = %q, want it untouched", b)
	}
	if exists(tmpPath(path)) {
		t.Error("partial version not deleted")
	}
}

// TestWriteLeavesNoTempFiles checks that a write cleans up after itself.
func TestWriteLeavesNoTempFiles(t *testing.T) {
	needExifTool(t)
	dir := t.TempDir()
	path := testImage(t, dir, "photo.jpg")
	before, _ := os.ReadFile(path)
	if _, err := newTagger(t, "car").tag(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("folder has %q, want only photo.jpg", names)
	}
	if after, _ := os.ReadFile(path); bytes.Equal(before, after) {
		t.Error("image not written")
	}
}
