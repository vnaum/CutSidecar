package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDebugLogsDoNotContainCredentials(t *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<?xml version="1.0"?><methodResponse><params><param><value><struct><member><name>success</name><value><boolean>1</boolean></value></member></struct></value></param></params></methodResponse>`)
	}))
	defer s.Close()
	c, err := newClient(s.URL, "Guest-User")
	if err != nil {
		t.Fatal(err)
	}
	c.http = s.Client()
	if _, err = c.authenticate(context.Background(), "private-login", "private-password", 300); err != nil {
		t.Fatal(err)
	}
	log := output.String()
	if !strings.Contains(log, "client.authenticateUser") {
		t.Fatal("missing method in debug log")
	}
	for _, secret := range []string{"private-login", "private-password"} {
		if strings.Contains(log, secret) {
			t.Fatalf("credential leaked in logs: %s", secret)
		}
	}
}
