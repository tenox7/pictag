package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// A write goes through two hidden files next to the image, so that a write
// cut off by a power cut, a crash or kill -9 can be finished on the next run:
//
//	.NAME.pictag-tmp  exiftool writes the new version here. It can be
//	                  partial. The image is not touched yet.
//	.NAME.pictag-new  the new version, whole and on disk. pictag copies it
//	                  into the image, then deletes it.
//
// pictag copies into the image, and does not rename over it, so the image
// keeps its creation date, Finder tags and hard links. It also keeps the
// modification date.

func tmpPath(path string) string { return hiddenPath(path, ".pictag-tmp") }
func newPath(path string) string { return hiddenPath(path, ".pictag-new") }

func hiddenPath(path, suffix string) string {
	dir, name := filepath.Split(path)
	return filepath.Join(dir, "."+name+suffix)
}

// replace changes path with the exiftool edit arguments args.
func replace(path string, args []string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, next := tmpPath(path), newPath(path)
	os.Remove(tmp) // left by a cut run; the image was not touched

	if _, err := exiftool(append(args, "-o", tmp, path)...); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := commit(tmp, next, fi.ModTime()); err != nil {
		os.Remove(tmp)
		return err
	}
	return finish(path, next)
}

// commit gives tmp the date mtime, makes it whole on disk, and renames it
// to next. From then on, a cut write can be finished.
func commit(tmp, next string, mtime time.Time) error {
	if err := os.Chtimes(tmp, mtime, mtime); err != nil {
		return err
	}
	if err := syncFile(tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, next); err != nil {
		return err
	}
	syncDir(filepath.Dir(next))
	return nil
}

// finish copies the whole new version next into path, gives path the date
// of next, and deletes next. If the copy fails after it changed path (disk
// full), finish renames next over path, so path is whole again.
func finish(path, next string) error {
	ni, err := os.Stat(next)
	if err != nil {
		return err
	}
	changed, err := copyInto(path, next)
	if err != nil && changed {
		if os.Rename(next, path) == nil {
			return fmt.Errorf("%w; replaced the file instead, so it lost its creation date and Finder tags", err)
		}
	}
	if err != nil {
		return fmt.Errorf("%w; the new version is in %s, the next run tries again", err, next)
	}
	if err := os.Chtimes(path, ni.ModTime(), ni.ModTime()); err != nil {
		return err
	}
	return os.Remove(next)
}

// finishCut finishes a write that was cut off: it deletes a partial new
// version, and copies a whole one into path. It reports whether path had a
// whole new version to finish.
func finishCut(path string) (bool, error) {
	os.Remove(tmpPath(path))
	next := newPath(path)
	if _, err := os.Stat(next); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return true, finish(path, next)
}

// copyInto overwrites dst with the bytes of src, in place, and syncs it to
// disk. changed reports whether dst may have changed.
func copyInto(dst, src string) (changed bool, err error) {
	in, err := os.Open(src)
	if err != nil {
		return false, err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY, 0)
	if err != nil {
		return false, err
	}
	n, err := io.Copy(out, in)
	if err == nil {
		err = out.Truncate(n)
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return true, err
}

func syncFile(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	err = f.Sync()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// syncDir makes a rename in dir durable. Some systems cannot sync a folder;
// there the rename becomes durable a little later.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
}
