package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// BarkPayload is the JSON request body for Bark's POST /push endpoint.
type BarkPayload struct {
	BarkDefaults

	Title      string `json:"title,omitempty"`
	Subtitle   string `json:"subtitle,omitempty"`
	Body       string `json:"body,omitempty"`
	Markdown   string `json:"markdown,omitempty"`
	Copy       string `json:"copy,omitempty"`
	ID         string `json:"id,omitempty"`
	DeviceKey  string `json:"device_key,omitempty"`
	Ciphertext string `json:"ciphertext,omitempty"`
	IV         string `json:"iv,omitempty"`
}

func postBark(endpoint string, payload BarkPayload, timeout time.Duration) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Timeout: timeout}).Post(endpoint, "application/json; charset=utf-8", bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bark returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	var res struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(respBody, &res); err != nil {
		return fmt.Errorf("unexpected bark response: %w", err)
	}
	if res.Code != 200 {
		return fmt.Errorf("bark error %d: %s", res.Code, res.Message)
	}
	return nil
}

func printDryRun(w io.Writer, endpoint string, payload BarkPayload) {
	payload.DeviceKey = strings.Repeat("*", len(payload.DeviceKey))
	b, _ := json.MarshalIndent(payload, "", "  ")
	_, _ = fmt.Fprintf(w, "POST %s\n%s\n", endpoint, b)
}
