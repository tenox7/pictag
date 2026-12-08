package main

import (
	"context"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// testImage writes a small image to dir and returns its path.
func testImage(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	if filepath.Ext(name) == ".png" {
		err = png.Encode(f, img)
	} else {
		err = jpeg.Encode(f, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func needExifTool(t *testing.T) {
	t.Helper()
	if checkExifTool() != nil {
		t.Skip("exiftool not on PATH")
	}
}

// setTags runs exiftool to set tags, as another app would.
func setTags(t *testing.T, path string, args ...string) {
	t.Helper()
	args = append(append([]string{"-overwrite_original"}, args...), path)
	if out, err := exec.Command("exiftool", args...).CombinedOutput(); err != nil {
		t.Fatalf("exiftool: %v: %s", err, out)
	}
}

func mustRead(t *testing.T, path string) fileTags {
	t.Helper()
	x, err := readTags(path)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func newTagger(t *testing.T, reply string) *tagger {
	return &tagger{model: newOllama(fakeOllama(t, reply, "stop").URL, "test")}
}

func wantSkip(t *testing.T, err error) {
	t.Helper()
	var se skipError
	if !errors.As(err, &se) {
		t.Errorf("err = %v, want a skip", err)
	}
}

// TestRetagKeepsOwnTags checks the main promise: tags set by hand stay, a
// re-run replaces only the tags pictag added, and -u removes them.
func TestRetagKeepsOwnTags(t *testing.T) {
	needExifTool(t)
	ctx := context.Background()
	for _, name := range []string{"photo.jpg", "drawing.png"} {
		t.Run(name, func(t *testing.T) {
			path := testImage(t, t.TempDir(), name)
			// A tag set by hand, as XnView MP would, plus a number-like tag.
			setTags(t, path, "-XMP-dc:Subject=Family", "-XMP-dc:Subject=2024")

			if _, err := newTagger(t, "car, family, red").tag(ctx, path); err != nil {
				t.Fatal(err)
			}
			want := fileTags{
				Subject: []string{"Family", "2024", "car", "red"},
				Tagger:  "ollama/test",
				Added:   []string{"car", "red"},
			}
			if got := mustRead(t, path); !reflect.DeepEqual(got, want) {
				t.Fatalf("after first run:\n got %+v\nwant %+v", got, want)
			}

			second := newTagger(t, "boat, blue")
			if _, err := second.tag(ctx, path); err != nil {
				t.Fatal(err)
			}
			want.Subject = []string{"Family", "2024", "boat", "blue"}
			want.Added = []string{"boat", "blue"}
			if got := mustRead(t, path); !reflect.DeepEqual(got, want) {
				t.Fatalf("after re-run:\n got %+v\nwant %+v", got, want)
			}

			second.skipTagged = true
			_, err := second.tag(ctx, path)
			wantSkip(t, err)

			removed, err := (&tagger{}).untag(ctx, path)
			if err != nil || !reflect.DeepEqual(removed, []string{"boat", "blue"}) {
				t.Fatalf("untag = %q, %v", removed, err)
			}
			want = fileTags{Subject: []string{"Family", "2024"}}
			if got := mustRead(t, path); !reflect.DeepEqual(got, want) {
				t.Fatalf("after undo:\n got %+v\nwant %+v", got, want)
			}
			_, err = (&tagger{}).untag(ctx, path)
			wantSkip(t, err)
		})
	}
}

// TestIPTCKeywords checks that IPTC-only keywords are copied to XMP, that
// IPTC is not written, and that XMP wins when a file has both.
func TestIPTCKeywords(t *testing.T) {
	needExifTool(t)
	ctx := context.Background()
	dir := t.TempDir()

	old := testImage(t, dir, "picasa.jpg")
	setTags(t, old, "-IPTC:Keywords=Picasa")
	if _, err := newTagger(t, "car").tag(ctx, old); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, old).Subject; !reflect.DeepEqual(got, []string{"Picasa", "car"}) {
		t.Errorf("subject = %q, want IPTC keyword copied", got)
	}
	out, _ := exec.Command("exiftool", "-s3", "-IPTC:Keywords", old).Output()
	if string(out) != "Picasa\n" {
		t.Errorf("IPTC changed to %q", out)
	}

	both := testImage(t, dir, "both.jpg")
	setTags(t, both, "-IPTC:Keywords=Stale", "-XMP-dc:Subject=Mine")
	if _, err := newTagger(t, "car").tag(ctx, both); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, both).Subject; !reflect.DeepEqual(got, []string{"Mine", "car"}) {
		t.Errorf("subject = %q, want XMP to win", got)
	}
}

// TestKeepsFileInfo checks that a write keeps the modification date and
// hard links.
func TestKeepsFileInfo(t *testing.T) {
	needExifTool(t)
	dir := t.TempDir()
	path := testImage(t, dir, "photo.jpg")
	link := filepath.Join(dir, "link.jpg")
	if err := os.Link(path, link); err != nil {
		t.Skip("no hard links:", err)
	}
	date := time.Date(1999, 1, 2, 12, 34, 0, 0, time.Local)
	if err := os.Chtimes(path, date, date); err != nil {
		t.Fatal(err)
	}

	if _, err := newTagger(t, "car").tag(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !fi.ModTime().Equal(date) {
		t.Errorf("modification date changed to %v", fi.ModTime())
	}
	if li, err := os.Stat(link); err != nil || !os.SameFile(fi, li) {
		t.Error("hard link broken")
	}
	if got := mustRead(t, link).Subject; !reflect.DeepEqual(got, []string{"car"}) {
		t.Errorf("link subject = %q", got)
	}
}

func TestReadOnlySkipped(t *testing.T) {
	path := testImage(t, t.TempDir(), "photo.jpg")
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	_, err := newTagger(t, "car").tag(context.Background(), path)
	wantSkip(t, err)
	_, err = (&tagger{}).untag(context.Background(), path)
	wantSkip(t, err)
	if after, _ := os.ReadFile(path); !reflect.DeepEqual(before, after) {
		t.Error("read-only file changed")
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	path := testImage(t, t.TempDir(), "photo.jpg")
	before, _ := os.ReadFile(path)
	tg := newTagger(t, "car")
	tg.dryRun = true
	tags, err := tg.tag(context.Background(), path)
	if err != nil || !reflect.DeepEqual(tags, []string{"car"}) {
		t.Fatalf("tag = %q, %v", tags, err)
	}
	if after, _ := os.ReadFile(path); !reflect.DeepEqual(before, after) {
		t.Error("dry run changed the file")
	}
}

func TestFindImages(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"sub", ".hidden", "Photos Library.photoslibrary/originals", "x.lrdata"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"a.jpg", "b.PNG", "c.cr2", "._a.jpg", "notes.txt", "sub/d.tiff",
		".hidden/e.jpg", "Photos Library.photoslibrary/originals/f.jpg", "x.lrdata/g.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, p), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rel := func(paths []string) []string {
		var out []string
		for _, p := range paths {
			r, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(r))
		}
		return out
	}
	check := func(name string, args []string, recurse bool, wantFiles, wantSkipped []string) {
		t.Helper()
		files, skipped, err := findImages(args, recurse)
		if err != nil || !reflect.DeepEqual(rel(files), wantFiles) || !reflect.DeepEqual(rel(skipped), wantSkipped) {
			t.Errorf("%s: files %q, skipped %q, err %v; want %q, %q",
				name, rel(files), rel(skipped), err, wantFiles, wantSkipped)
		}
	}

	check("flat", []string{dir}, false, []string{"a.jpg", "b.PNG"}, nil)
	check("recurse", []string{dir}, true, []string{"a.jpg", "b.PNG", "sub/d.tiff"},
		[]string{"Photos Library.photoslibrary", "x.lrdata"})
	if err := os.Link(filepath.Join(dir, "a.jpg"), filepath.Join(dir, "sub/link.jpg")); err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(dir, "a.jpg")
	check("duplicates", []string{dir, a, filepath.Join(dir, "sub")}, true,
		[]string{"a.jpg", "b.PNG", "sub/d.tiff"},
		[]string{"Photos Library.photoslibrary", "x.lrdata"})
	inLib := filepath.Join(dir, "Photos Library.photoslibrary/originals")
	check("library arg", []string{inLib, filepath.Join(inLib, "f.jpg")}, true, nil,
		[]string{"Photos Library.photoslibrary/originals", "Photos Library.photoslibrary/originals/f.jpg"})
}
