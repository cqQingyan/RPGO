// Package webhook delivers POST notifications when room events occur.
package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"
)

// Event types.
const (
	EventMessage = "message.created"
	EventSwarm   = "swarm.step"
	EventStatus  = "room.status_changed"
)

// Payload is the JSON body sent to each webhook endpoint.
type Payload struct {
	Event     string         `json:"event"`
	RoomID    string         `json:"room_id"`
	Timestamp string         `json:"timestamp"`
	Data      map[string]any `json:"data"`
}

// Dispatcher fires webhooks asynchronously.
type Dispatcher struct {
	urls   []string
	client *http.Client
}

// New creates a Dispatcher targeting the given comma-separated URLs.
func New(rawURLs string) *Dispatcher {
	var urls []string
	for _, u := range strings.Split(rawURLs, ",") {
		u = strings.TrimSpace(u)
		if u != "" {
			urls = append(urls, u)
		}
	}
	return &Dispatcher{
		urls: urls,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Enabled returns true if at least one URL is configured.
func (d *Dispatcher) Enabled() bool { return len(d.urls) > 0 }

// Fire sends the payload to all configured URLs in the background.
func (d *Dispatcher) Fire(event, roomID string, data map[string]any) {
	if !d.Enabled() {
		return
	}
	p := Payload{
		Event:     event,
		RoomID:    roomID,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Data:      data,
	}
	body, err := json.Marshal(p)
	if err != nil {
		return
	}
	for _, u := range d.urls {
		go d.post(u, body)
	}
}

func (d *Dispatcher) post(url string, body []byte) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		log.Printf("webhook: build request %s: %v", url, err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.client.Do(req)
	if err != nil {
		log.Printf("webhook: POST %s: %v", url, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		log.Printf("webhook: POST %s returned %s", url, resp.Status)
	}
}
