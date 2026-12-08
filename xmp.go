package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// fileTags are the keywords of an image and pictag's record of its own.
type fileTags struct {
	Subject []string // XMP dc:subject: the keywords that photo apps show and search
	Tagger  string   // the model that tagged the file; empty if pictag did not
	Added   []string // the keywords pictag added to Subject
}

// exiftoolConfig defines the private XMP-pictag namespace. It records which
// keywords pictag added, so a re-run replaces them and keeps the user's own.
// Other apps ignore it.
const exiftoolConfig = `%Image::ExifTool::UserDefined = (
    'Image::ExifTool::XMP::Main' => {
        pictag => { SubDirectory => { TagTable => 'Image::ExifTool::UserDefined::pictag' } },
    },
);
%Image::ExifTool::UserDefined::pictag = (
    GROUPS    => { 0 => 'XMP', 1 => 'XMP-pictag', 2 => 'Image' },
    NAMESPACE => { 'pictag' => 'https://github.com/tenox7/pictag/ns/1.0/' },
    WRITABLE  => 'string',
    tagger => { Name => 'PictagTagger' },
    date   => { Name => 'PictagDate' },
    tags   => { Name => 'PictagTags', List => 'Bag' },
);
1;
`

// checkExifTool returns an install hint if exiftool is not on PATH.
func checkExifTool() error {
	if _, err := exec.LookPath("exiftool"); err != nil {
		return errors.New("exiftool not found on PATH; install it: " +
			"brew install exiftool, apt install libimage-exiftool-perl, or https://exiftool.org")
	}
	return nil
}

// readTags reads the keywords of path and pictag's record. A file with no
// XMP keywords gives its IPTC keywords, as photo apps do: old apps such as
// Picasa wrote only IPTC. writeTags then copies them to XMP, so apps that
// read XMP still show them.
func readTags(path string) (fileTags, error) {
	out, err := exiftool("-j", "-XMP-dc:Subject", "-IPTC:Keywords", "-XMP-pictag:all", path)
	if err != nil {
		return fileTags{}, err
	}
	var res []struct {
		Subject      stringList // XMP dc:subject
		Keywords     stringList // IPTC Keywords
		PictagTagger stringList
		PictagTags   stringList
	}
	if err := json.Unmarshal(out, &res); err != nil || len(res) != 1 {
		return fileTags{}, fmt.Errorf("exiftool: bad reply for %s", path)
	}
	r := res[0]
	subject := r.Subject
	if len(subject) == 0 {
		subject = r.Keywords
	}
	return fileTags{
		Subject: subject,
		Tagger:  strings.Join(r.PictagTagger, " "),
		Added:   r.PictagTags,
	}, nil
}

// writeTags writes t to path: XMP dc:subject and pictag's record. With no
// Tagger, it deletes the record. replace makes the write safe.
func writeTags(path string, t fileTags) error {
	return replace(path, editArgs(t, time.Now()))
}

// editArgs returns the exiftool arguments that write t. Repeating a list
// tag replaces the whole list; an empty value deletes it.
func editArgs(t fileTags, now time.Time) []string {
	var args []string
	args = appendList(args, "XMP-dc:Subject", t.Subject)
	if t.Tagger == "" {
		args = append(args, "-XMP-pictag:all=")
	} else {
		args = append(args,
			"-XMP-pictag:PictagTagger="+t.Tagger,
			"-XMP-pictag:PictagDate="+now.Format(time.RFC3339),
		)
		args = appendList(args, "XMP-pictag:PictagTags", t.Added)
	}
	return args
}

func appendList(args []string, tag string, values []string) []string {
	if len(values) == 0 {
		return append(args, "-"+tag+"=")
	}
	for _, v := range values {
		args = append(args, "-"+tag+"="+v)
	}
	return args
}

// exiftool runs exiftool with the pictag namespace and returns its output.
// The last argument is the file. exiftool runs detached, so Ctrl-C does not
// cut it off.
func exiftool(args ...string) ([]byte, error) {
	config, err := exiftoolConfigPath()
	if err != nil {
		return nil, fmt.Errorf("writing exiftool config: %w", err)
	}
	// A file name that starts with "-" would read as an option.
	if file := args[len(args)-1]; strings.HasPrefix(file, "-") {
		args[len(args)-1] = "." + string(filepath.Separator) + file
	}
	cmd := exec.Command("exiftool", append([]string{"-config", config}, args...)...)
	detach(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("exiftool: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// exiftoolConfigPath writes exiftoolConfig to the user cache folder once and
// returns its path.
var exiftoolConfigPath = sync.OnceValues(func() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	dir = filepath.Join(dir, "pictag")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "exiftool.config")
	if b, err := os.ReadFile(path); err == nil && string(b) == exiftoolConfig {
		return path, nil
	}
	return path, os.WriteFile(path, []byte(exiftoolConfig), 0o644)
})

// stringList decodes an exiftool JSON value, a list or a single value, as
// text. exiftool writes values that look like numbers ("2024") as numbers.
type stringList []string

func (l *stringList) UnmarshalJSON(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber() // keep numbers as written
	var v any
	if err := dec.Decode(&v); err != nil {
		return err
	}
	items, ok := v.([]any)
	if !ok {
		items = []any{v}
	}
	*l = nil
	for _, it := range items {
		if it == nil {
			continue
		}
		if s := fmt.Sprint(it); s != "" {
			*l = append(*l, s)
		}
	}
	return nil
}
