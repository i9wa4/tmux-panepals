package adapter

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestSocketAcknowledgesQueuedEvent(t *testing.T) {
	queue := t.TempDir()
	result := make(chan error, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var upgrader websocket.Upgrader
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			result <- err
			return
		}
		defer func() { _ = c.Close() }()
		if err = c.WriteMessage(websocket.TextMessage, []byte(`{"type":"events_api","envelope_id":"event-a","payload":{"team_id":"T1","event":{"type":"message","channel":"C1234","text":"hello","user":"U1","ts":"1700000001.000001"}}}`)); err != nil {
			result <- err
			return
		}
		var ack map[string]string
		if err = c.ReadJSON(&ack); err != nil {
			result <- err
			return
		}
		entries, err := os.ReadDir(queue)
		if err != nil || len(entries) != 1 || ack["envelope_id"] != "event-a" {
			result <- fmt.Errorf("queue %v ack %v: %v", entries, ack, err)
			return
		}
		result <- c.WriteJSON(map[string]string{"type": "disconnect"})
	}))
	defer server.Close()
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	old := websocket.DefaultDialer
	websocket.DefaultDialer = &websocket.Dialer{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	defer func() { websocket.DefaultDialer = old }()
	s := slackBridge{team: "T1", channel: "C1234", client: &http.Client{Transport: slackTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/api/apps.connections.open" {
			t.Fatal(r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"ok":true,"url":"%s"}`, "wss"+strings.TrimPrefix(server.URL, "https"))))}, nil
	})}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := s.socket(ctx, "test", queue, nil); err != nil {
		t.Fatal(err)
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}
