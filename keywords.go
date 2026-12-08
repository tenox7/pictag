package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// prompt asks for tags that search well in XnView MP, digiKam and Lightroom:
// one word per tag, so a search for "car" finds the photo.
const prompt = "List 10-20 tags that describe this image, for search. " +
	"Cover the main objects and subjects, colours, the medium (photo, drawing, " +
	"painting, illustration, render, screenshot), the style, the setting and the mood. " +
	"One lowercase, singular English word per tag. Do not repeat a word. " +
	"Reply with only the tags, comma-separated, on one line. No sentences, no numbering."

const (
	maxTags     = 25 // models that ramble add noise
	maxTagBytes = 64 // the IPTC Keywords limit, which other apps expect
)

// stopWords are dropped when a multi-word tag is split into words.
var stopWords = map[string]bool{
	"a": true, "an": true, "the": true, "of": true, "and": true, "or": true, "with": true,
	"in": true, "on": true, "at": true, "to": true, "for": true, "by": true, "from": true,
	"as": true, "is": true, "are": true, "its": true, "this": true, "that": true,
	"no": true, "not": true,
}

// negations start tags that say what is not in the image.
var negations = map[string]bool{"no": true, "not": true, "non": true, "without": true}

var bulletRE = regexp.MustCompile(`^(?:[-*•#]+\s*|\d+[.)]\s+)`)

// parseTags turns the model's reply into clean tags. It skips any lead-in
// before a "Tags:" or "Keywords:" marker.
func parseTags(text string) []string {
	lower := strings.ToLower(text)
	for _, marker := range []string{"keywords:", "tags:"} {
		if i := strings.LastIndex(lower, marker); i >= 0 {
			text = text[i+len(marker):]
			break
		}
	}
	return cleanTags(strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n'
	}))
}

// cleanTags makes one lowercase word per tag, with no markdown or numbering,
// no duplicates, at most maxTagBytes each and at most maxTags in all.
// Multi-word tags are split ("bald eagle" -> "bald", "eagle").
func cleanTags(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.ToLower(strings.TrimSpace(t))
		t = bulletRE.ReplaceAllString(t, "")
		t = strings.NewReplacer("*", " ", "`", " ", "\"", " ", "_", " ", "/", " ").Replace(t)
		words := strings.Fields(t)
		if len(words) > 4 { // a sentence slipped in
			continue
		}
		if len(words) > 1 && negations[words[0]] { // "no clouds" is not "clouds"
			continue
		}
		for _, w := range words {
			w = strings.TrimSuffix(strings.TrimSuffix(w, "'s"), "’s")
			w = strings.Trim(w, ".,:;!?'#()[]-")
			if w == "" || stopWords[w] || seen[w] {
				continue
			}
			for len(w) > maxTagBytes {
				_, n := utf8.DecodeLastRuneInString(w)
				w = w[:len(w)-n]
			}
			if len(out) == maxTags {
				return out
			}
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// mergeKeywords returns old followed by the keywords of add that old lacks.
// Matching ignores case. Empty keywords are dropped.
func mergeKeywords(old, add []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, k := range slices.Concat(old, add) {
		k = strings.TrimSpace(k)
		key := strings.ToLower(k)
		if k == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, k)
	}
	return out
}

// removeKeywords returns list without the keywords in drop. Matching ignores case.
func removeKeywords(list, drop []string) []string {
	skip := map[string]bool{}
	for _, k := range drop {
		skip[strings.ToLower(strings.TrimSpace(k))] = true
	}
	var out []string
	for _, k := range list {
		if !skip[strings.ToLower(strings.TrimSpace(k))] {
			out = append(out, k)
		}
	}
	return out
}
