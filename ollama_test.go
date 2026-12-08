package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// fakeOllama serves /api/show and /api/generate. generate returns reply
// with done_reason.
func fakeOllama(t *testing.T, reply, doneReason string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("bad request body: %v", err)
		}
		switch r.URL.Path {
		case "/api/show":
			if req["model"] != "test" {
				w.WriteHeader(http.StatusNotFound)
				json.NewEncoder(w).Encode(map[string]string{"error": "model not found"})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"capabilities": []string{"completion", "vision"}})
		case "/api/generate":
			if imgs, _ := req["images"].([]any); len(imgs) != 1 {
				t.Errorf("want 1 image, got %v", req["images"])
			}
			opts, _ := req["options"].(map[string]any)
			if opts["num_predict"] != float64(maxTokens) {
				t.Errorf("num_predict = %v, want %d", opts["num_predict"], maxTokens)
			}
			json.NewEncoder(w).Encode(map[string]any{"response": reply, "done": true, "done_reason": doneReason})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestOllamaTags(t *testing.T) {
	srv := fakeOllama(t, "car, red, street", "stop")
	o := newOllama(srv.URL, "test")
	if err := o.check(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := o.tags(context.Background(), []byte("jpeg"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"car", "red", "street"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tags = %q, want %q", got, want)
	}
}

func TestOllamaTagsCutOff(t *testing.T) {
	srv := fakeOllama(t, "car, red, stre", "length")
	got, err := newOllama(srv.URL, "test").tags(context.Background(), []byte("jpeg"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"car", "red"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tags = %q, want %q", got, want)
	}
}

func TestOllamaCheckMissingModel(t *testing.T) {
	srv := fakeOllama(t, "", "stop")
	err := newOllama(srv.URL, "nope").check(context.Background())
	if err == nil || !strings.Contains(err.Error(), "model not found") {
		t.Errorf("check = %v, want model not found", err)
	}
}

func TestOllamaURL(t *testing.T) {
	tests := map[string]string{
		"localhost:11434":            "http://localhost:11434",
		"0.0.0.0":                    "http://0.0.0.0:11434",
		"gpu-box":                    "http://gpu-box:11434",
		"[::1]":                      "http://[::1]:11434",
		"http://gpu-box:8080/":       "http://gpu-box:8080",
		"https://ollama.example.com": "https://ollama.example.com",
	}
	for in, want := range tests {
		if got := ollamaURL(in); got != want {
			t.Errorf("ollamaURL(%q) = %q, want %q", in, got, want)
		}
	}
}
