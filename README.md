# pictag

pictag adds search tags to your pictures with a local AI model.
It writes the tags as XMP keywords (`dc:subject`) inside each file.
[XnView MP](https://www.xnview.com/en/xnviewmp/), digiKam, Lightroom, darktable, Shotwell and other viewers show and search these keywords.

```
$ pictag -r trip
3 image(s), model llava
[1/3  33%] trip/beach.jpg: beach, sea, sand, sky, blue, summer
[2/3  66%] trip/city.png: city, skyline, skyscraper, night, lights
[3/3 100%] trip/old.jpg: skipped, read-only
```

| Feature | |
|---|---|
| Formats | JPEG, PNG, TIFF, WebP. RAW files are skipped |
| Tags | XMP `dc:subject`. One lowercase word per tag, at most 25 |
| AI model | an [Ollama](https://ollama.com) vision model on your computer. The default is `llava` |
| Your tags | stay. A new run replaces only the tags pictag added. `-u` removes them |
| IPTC keywords | copied to XMP if the file has no XMP keywords. IPTC is never written |
| Files | pixels, dates, Finder tags and hard links stay |
| Skipped | read-only files and photo app libraries (Apple Photos, iPhoto, Aperture, Lightroom previews) |
| Stop | Ctrl-C, kill or a closed terminal stop after the files in progress. The next run finishes a write that a power cut or crash stopped |
| Record | pictag keeps a list of the tags it added in a private XMP namespace (`XMP-pictag`) |

## Requirements

| Tool | Install |
|---|---|
| [ExifTool](https://exiftool.org) | `brew install exiftool`, `apt install libimage-exiftool-perl`, or download it from exiftool.org |
| [Ollama](https://ollama.com) and a vision model | `ollama pull llava` |
| [Go](https://go.dev) 1.26 or later | to build or `go run` pictag |

## Quick start

1. Install ExifTool and Ollama, then get a model: `ollama pull llava`.
2. Tag a folder: `go run github.com/tenox7/pictag@latest -r ~/Pictures`.

To install it, run `go install github.com/tenox7/pictag@latest`.

## Flags

| Flag | Use |
|---|---|
| `-r` | recurse into subfolders |
| `-n` | dry run: print the tags, write nothing |
| `-s` | skip files pictag tagged before |
| `-u` | undo: remove the tags pictag added |
| `-model NAME` | Ollama vision model, default `llava` |
| `-host HOST` | Ollama server, default `$OLLAMA_HOST` or `localhost:11434` |
| `-w N` | parallel workers, default 1 |

## Build

```
go build
go test ./...
```

## Credits

pictag is the `--tags-only` mode of [ImageArc](https://github.com/robouden/imagearc), as a small tool of its own.
