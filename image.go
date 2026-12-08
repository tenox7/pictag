package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

// maxEdge caps the longest edge of the image sent to the model. Vision models
// scale images down anyway; a small upload is faster.
const maxEdge = 1568

// imageExts are the formats pictag tags. exiftool writes XMP inside them.
// RAW files are not here: pictag does not change them.
var imageExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".tif": true, ".tiff": true, ".webp": true,
}

func isImage(path string) bool {
	return imageExts[strings.ToLower(filepath.Ext(path))]
}

// appLibraries are the folders where photo apps keep their own images.
// pictag does not change files there: the app owns them.
var appLibraries = map[string]bool{
	".photoslibrary": true, // Apple Photos
	".photolibrary":  true, // iPhoto
	".aplibrary":     true, // Aperture
	".lrdata":        true, // Lightroom previews
}

func isAppLibrary(name string) bool {
	return appLibraries[strings.ToLower(filepath.Ext(name))]
}

// inAppLibrary reports whether path is a photo app library or is in one.
func inAppLibrary(path string) bool {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	for _, name := range strings.Split(filepath.ToSlash(path), "/") {
		if isAppLibrary(name) {
			return true
		}
	}
	return false
}

// findImages returns the images in args, and the paths it skipped because
// they are in a photo app library. A file argument is used as it is; a
// folder gives its images, and with recurse those of its subfolders.
// Hidden files and folders are skipped, such as the "._" files of macOS.
func findImages(args []string, recurse bool) (files, skipped []string, err error) {
	for _, arg := range args {
		fi, err := os.Stat(arg)
		if err != nil {
			return nil, nil, err
		}
		if inAppLibrary(arg) {
			skipped = append(skipped, arg)
			continue
		}
		if !fi.IsDir() {
			files = append(files, arg)
			continue
		}
		err = filepath.WalkDir(arg, func(path string, d fs.DirEntry, err error) error {
			if err != nil || path == arg {
				return err
			}
			hidden := strings.HasPrefix(d.Name(), ".")
			switch {
			case d.IsDir() && (!recurse || hidden):
				return filepath.SkipDir
			case d.IsDir() && isAppLibrary(d.Name()):
				skipped = append(skipped, path)
				return filepath.SkipDir
			case d.Type().IsRegular() && !hidden && isImage(path):
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	return unique(files), skipped, nil
}

// unique drops each file that is the same file as an earlier one: a path
// given twice, or a hard link. Two workers must never write one file.
func unique(files []string) []string {
	seen := map[int64][]os.FileInfo{} // by size, to compare few files
	var out []string
	for _, path := range files {
		fi, err := os.Stat(path)
		if err != nil {
			out = append(out, path) // tag reports the error
			continue
		}
		same := func(s os.FileInfo) bool { return os.SameFile(s, fi) }
		if slices.ContainsFunc(seen[fi.Size()], same) {
			continue
		}
		seen[fi.Size()] = append(seen[fi.Size()], fi)
		out = append(out, path)
	}
	return out
}

// loadImage returns the image at path as a JPEG for the model, at most
// maxEdge pixels on its longest edge. If Go cannot decode the file, it
// returns the file as it is and lets Ollama try.
func loadImage(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return os.ReadFile(path)
	}
	var buf bytes.Buffer
	err = jpeg.Encode(&buf, shrink(img, maxEdge), &jpeg.Options{Quality: 90})
	return buf.Bytes(), err
}

// shrink scales img down so its longest edge is at most edge, on a white
// background: JPEG has no transparency, and black would hide dark shapes.
func shrink(img image.Image, edge int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > edge {
		w = max(1, w*edge/long)
		h = max(1, h*edge/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	return dst
}
