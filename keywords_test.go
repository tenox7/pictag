package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseTags(t *testing.T) {
	tests := []struct {
		name, in string
		want     []string
	}{
		{"plain", "car, red, street", []string{"car", "red", "street"}},
		{"lead-in", "Here are the tags:\ncar, red", []string{"car", "red"}},
		{"markdown", "**Keywords:** Mandala, Dragon., **red**, 1. yellow, mandala",
			[]string{"mandala", "dragon", "red", "yellow"}},
		{"lines", "- car\n- red\n3) blue", []string{"car", "red", "blue"}},
		{"split words", "bald eagle, the sky", []string{"bald", "eagle", "sky"}},
		{"possessive", "dog's, cat’s", []string{"dog", "cat"}},
		{"sentence dropped", "car, this is a photo of a car on a road", []string{"car"}},
		{"duplicates", "Car, car, CAR", []string{"car"}},
		{"negation dropped", "sky, no clouds, without people, no", []string{"sky"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseTags(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseTags(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestCleanTagsLimits(t *testing.T) {
	var many []string
	for i := range 40 {
		many = append(many, "tag"+strings.Repeat("x", i))
	}
	if got := cleanTags(many); len(got) != maxTags {
		t.Errorf("got %d tags, want %d", len(got), maxTags)
	}

	long := strings.Repeat("é", 40) // 80 bytes
	got := cleanTags([]string{long})
	if len(got) != 1 || len(got[0]) > maxTagBytes || !strings.HasPrefix(long, got[0]) {
		t.Errorf("long tag cut to %q", got)
	}
}

func TestMergeAndRemoveKeywords(t *testing.T) {
	got := mergeKeywords([]string{"Family", "trip"}, []string{"family", "beach", " ", "Trip"})
	if want := []string{"Family", "trip", "beach"}; !reflect.DeepEqual(got, want) {
		t.Errorf("mergeKeywords = %q, want %q", got, want)
	}
	got = removeKeywords([]string{"Family", "beach", "sea"}, []string{"BEACH", "sea "})
	if want := []string{"Family"}; !reflect.DeepEqual(got, want) {
		t.Errorf("removeKeywords = %q, want %q", got, want)
	}
}
