package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
)

// maxTokens limits the model's reply. Some models (llava) do not stop
// listing tags; without a limit one image can take minutes.
const maxTokens = 200

// ollama asks a vision model on an Ollama server for tags.
type ollama struct {
	url    string // base URL, e.g. http://localhost:11434
	model  string
	client *http.Client
}

func newOllama(host, model string) *ollama {
	return &ollama{
		url:    ollamaURL(host),
		model:  model,
		client: &http.Client{Timeout: 10 * time.Minute}, // the first image also loads the model
	}
}

// ollamaURL turns an OLLAMA_HOST value ("host", "host:port" or a URL) into a
// base URL. Without a scheme the port defaults to 11434, as in Ollama.
func ollamaURL(host string) string {
	host = strings.TrimRight(host, "/")
	if strings.Contains(host, "://") {
		return host
	}
	if _, _, err := net.SplitHostPort(host); err != nil {
		host = net.JoinHostPort(strings.Trim(host, "[]"), "11434")
	}
	return "http://" + host
}

// name is what pictag records as the tagger, e.g. "ollama/llava".
func (o *ollama) name() string { return "ollama/" + o.model }

// check makes sure the server is up and the model is there and can see
// images, so a bad setup fails once, not once per file.
func (o *ollama) check(ctx context.Context) error {
	var show struct {
		Capabilities []string `json:"capabilities"`
	}
	if err := o.post(ctx, "/api/show", map[string]string{"model": o.model}, &show); err != nil {
		return err
	}
	// Old Ollama versions do not list capabilities.
	if len(show.Capabilities) > 0 && !slices.Contains(show.Capabilities, "vision") {
		return fmt.Errorf("model %s cannot see images; use a vision model such as llava or qwen2.5vl", o.model)
	}
	return nil
}

// tags sends a JPEG to the model and returns its tags.
func (o *ollama) tags(ctx context.Context, jpeg []byte) ([]string, error) {
	req := map[string]any{
		"model":      o.model,
		"prompt":     prompt,
		"images":     []string{base64.StdEncoding.EncodeToString(jpeg)},
		"stream":     false,
		"keep_alive": "15m", // keep the model loaded between images
		"options":    map[string]any{"num_predict": maxTokens},
	}
	var resp struct {
		Response   string `json:"response"`
		DoneReason string `json:"done_reason"`
	}
	if err := o.post(ctx, "/api/generate", req, &resp); err != nil {
		return nil, err
	}
	text := resp.Response
	if resp.DoneReason == "length" {
		// Cut off mid-list: drop the last tag, which may be cut.
		if i := strings.LastIndexAny(text, ",\n"); i > 0 {
			text = text[:i]
		}
	}
	return parseTags(text), nil
}

// post sends req as JSON to the API path and decodes the reply into resp.
func (o *ollama) post(ctx context.Context, path string, req, resp any) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	hreq.Header.Set("Content-Type", "application/json")

	hresp, err := o.client.Do(hreq)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("cannot reach Ollama at %s, is it running? %w", o.url, err)
	}
	defer hresp.Body.Close()

	if hresp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		json.NewDecoder(io.LimitReader(hresp.Body, 4096)).Decode(&e)
		if e.Error == "" {
			e.Error = hresp.Status
		}
		return fmt.Errorf("ollama: %s", e.Error)
	}
	if err := json.NewDecoder(hresp.Body).Decode(resp); err != nil {
		return fmt.Errorf("ollama: bad reply: %w", err)
	}
	return nil
}
