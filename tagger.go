package main

import (
	"context"
	"errors"
	"os"
	"sync"
)

// tagger adds tags from a vision model to images, or removes them.
type tagger struct {
	model      *ollama // not used to untag
	dryRun     bool    // write nothing
	skipTagged bool    // skip files pictag tagged before
}

// skipError reports why a file was skipped. A skip is not a failure.
type skipError string

func (e skipError) Error() string { return string(e) }

// tag tags one image and returns the model's tags. The file's own tags stay:
// pictag records which tags it added, and a re-run replaces only those. So
// tags set by hand in XnView MP or another app are never lost.
func (t *tagger) tag(ctx context.Context, path string) ([]string, error) {
	if err := t.check(path); err != nil {
		return nil, err
	}

	var old fileTags
	if !t.dryRun || t.skipTagged {
		var err error
		if old, err = readTags(path); err != nil {
			return nil, err
		}
		if t.skipTagged && old.Tagger != "" {
			return nil, skipError("already tagged by " + old.Tagger)
		}
	}

	img, err := loadImage(path)
	if err != nil {
		return nil, err
	}
	tags, err := t.model.tags(ctx, img)
	if ctx.Err() != nil {
		return nil, skipError("stopped") // nothing written yet
	}
	if err != nil {
		return nil, err
	}
	if len(tags) == 0 {
		return nil, errors.New("model returned no tags")
	}
	if t.dryRun {
		return tags, nil
	}

	own := removeKeywords(old.Subject, old.Added)
	err = writeTags(path, fileTags{
		Subject: mergeKeywords(own, tags),
		Tagger:  t.model.name(),
		Added:   removeKeywords(tags, own),
	})
	return tags, err
}

// untag removes the tags pictag added, and its record, and returns the tags
// it removed. The file's own tags stay.
func (t *tagger) untag(_ context.Context, path string) ([]string, error) {
	if err := t.check(path); err != nil {
		return nil, err
	}
	old, err := readTags(path)
	if err != nil {
		return nil, err
	}
	if old.Tagger == "" {
		return nil, skipError("not tagged by pictag")
	}
	own := removeKeywords(old.Subject, old.Added)
	removed := removeKeywords(old.Subject, own)
	if t.dryRun {
		return removed, nil
	}
	return removed, writeTags(path, fileTags{Subject: own})
}

// check returns a skipError for a file that pictag must not change.
func (t *tagger) check(path string) error {
	if !isImage(path) {
		return skipError("not JPEG, PNG, TIFF or WebP")
	}
	if t.dryRun {
		return nil
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.Mode().Perm()&0o222 == 0 {
		return skipError("read-only")
	}
	return nil
}

// result is the outcome for one file.
type result struct {
	path string
	tags []string
	err  error // a skipError if the file was skipped
}

// parallel runs fn on each file with n workers and sends one result per
// file. It closes the channel when all files are done or ctx is canceled.
func parallel(ctx context.Context, files []string, n int,
	fn func(context.Context, string) ([]string, error)) <-chan result {
	jobs := make(chan string)
	results := make(chan result)

	var wg sync.WaitGroup
	for range max(n, 1) {
		wg.Go(func() {
			for path := range jobs {
				tags, err := fn(ctx, path)
				results <- result{path: path, tags: tags, err: err}
			}
		})
	}

	go func() {
		send(ctx, jobs, files)
		close(jobs)
		wg.Wait()
		close(results)
	}()
	return results
}

// send sends files to jobs until all are sent or ctx is canceled.
func send(ctx context.Context, jobs chan<- string, files []string) {
	for _, f := range files {
		select {
		case jobs <- f:
		case <-ctx.Done():
			return
		}
	}
}
