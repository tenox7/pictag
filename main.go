// Command pictag asks a local Ollama vision model for search tags and writes
// them to the XMP dc:subject field inside each image, where XnView MP,
// digiKam and Lightroom read keywords.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
)

const usage = `pictag tags images with a local Ollama vision model.

Usage: pictag [flags] <folder|file>...

Tags go to XMP dc:subject inside JPEG, PNG, TIFF and WebP files.
Your own tags stay: a re-run replaces only the tags pictag added.
Pixels, file dates, Finder tags and hard links stay. RAW files,
read-only files and photo app libraries (Apple Photos, Lightroom)
are skipped. Ctrl-C stops after the files in progress. A write cut
off by a power cut or crash is finished on the next run.

Flags:
`

type options struct {
	model      string
	host       string
	recurse    bool
	skipTagged bool
	dryRun     bool
	undo       bool
	workers    int
}

func main() {
	var o options
	flag.StringVar(&o.model, "model", "llava", "Ollama vision model")
	flag.StringVar(&o.host, "host", envOr("OLLAMA_HOST", "localhost:11434"), "Ollama server (env OLLAMA_HOST)")
	flag.BoolVar(&o.recurse, "r", false, "recurse into subfolders")
	flag.BoolVar(&o.skipTagged, "s", false, "skip files pictag already tagged")
	flag.BoolVar(&o.dryRun, "n", false, "dry run: print the tags, write nothing")
	flag.BoolVar(&o.undo, "u", false, "undo: remove the tags pictag added")
	flag.IntVar(&o.workers, "w", 1, "parallel workers")
	flag.Usage = func() {
		fmt.Fprint(flag.CommandLine.Output(), usage)
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}

	// Ctrl-C, kill and a closed terminal stop the run after the files in
	// progress; they never cut off a write.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if err := run(ctx, o, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "pictag:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, o options, args []string) error {
	if err := checkExifTool(); err != nil {
		return err
	}
	files, skipped, err := findImages(args, o.recurse)
	if err != nil {
		return err
	}
	for _, path := range skipped {
		fmt.Println("skipped, in a photo app library:", path)
	}
	if len(files) == 0 {
		return errors.New("no images found")
	}
	if !o.dryRun {
		finishCutWrites(files)
	}

	t := &tagger{dryRun: o.dryRun, skipTagged: o.skipTagged}
	do, verb := t.tag, ""
	if o.undo {
		do, verb = t.untag, "removed "
		fmt.Printf("%d image(s), removing the tags pictag added\n", len(files))
	} else {
		t.model = newOllama(o.host, o.model)
		if err := t.model.check(ctx); err != nil {
			return err
		}
		fmt.Printf("%d image(s), model %s\n", len(files), o.model)
	}

	total := len(files)
	width := len(strconv.Itoa(total))
	var done, failed int
	for r := range parallel(ctx, files, o.workers, do) {
		done++
		prefix := fmt.Sprintf("[%*d/%d %3d%%] %s:", width, done, total, done*100/total, r.path)
		var skip skipError
		switch {
		case errors.As(r.err, &skip):
			fmt.Println(prefix, "skipped,", skip)
		case r.err != nil:
			failed++
			fmt.Println(prefix, "error:", r.err)
		default:
			fmt.Println(prefix, verb+list(r.tags))
		}
	}

	if ctx.Err() != nil {
		return errors.New("interrupted")
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d file(s) failed", failed, total)
	}
	return nil
}

// finishCutWrites finishes the writes that a power cut, a crash or kill -9
// cut off in an earlier run.
func finishCutWrites(files []string) {
	for _, path := range files {
		switch found, err := finishCut(path); {
		case err != nil:
			fmt.Println(path+": could not finish a write that was cut off:", err)
		case found:
			fmt.Println(path + ": finished a write that was cut off")
		}
	}
}

func list(tags []string) string {
	if len(tags) == 0 {
		return "(none)"
	}
	return strings.Join(tags, ", ")
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
