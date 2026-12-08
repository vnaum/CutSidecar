//go:build cli

package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestTerminalEvents(t *testing.T) {
	var requests []string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		req := string(data)
		requests = append(requests, req)
		switch {
		case strings.Contains(req, "client.authenticateUser"):
			io.WriteString(w, response(`<struct><member><name>success</name><value><boolean>1</boolean></value></member></struct>`))
		case strings.Contains(req, "client.getPendingPrintJobs"):
			io.WriteString(w, response(`<array><data><value><struct><member><name>job.id</name><value><string>job1</string></value></member><member><name>job.doc-name</name><value><string>page</string></value></member></struct></value></data></array>`))
		case strings.Contains(req, "client.getPrintJobPopupConfig"):
			io.WriteString(w, response(`<struct><member><name>print.conf.popup-type</name><value><string>Confirmation</string></value></member><member><name>print.conf.can-charge-to-personal</name><value><boolean>1</boolean></value></member></struct>`))
		case strings.Contains(req, "client.updatePendingPrintJob"):
			io.WriteString(w, response(`<array><data><value><boolean>1</boolean></value></data></array>`))
		case strings.Contains(req, "client.getClientDialogs"):
			io.WriteString(w, response(`<array><data><value><array><data><value><struct><member><name>type</name><value><string>TextDialog</string></value></member><member><name>uniqueID</name><value><string>d1</string></value></member><member><name>buttons</name><value><array><data><value><string>OK</string></value><value><string>CANCEL</string></value></data></array></value></member></struct></value><value><struct><member><name>job.id</name><value><string>job1</string></value></member></struct></value></data></array></value></data></array>`))
		case strings.Contains(req, "client.setClientDialogResponse"):
			io.WriteString(w, response(`<boolean>1</boolean>`))
		default:
			t.Errorf("unexpected request: %s", req)
		}
	}))
	defer srv.Close()
	c, err := newClient(srv.URL, "guest")
	if err != nil {
		t.Fatal(err)
	}
	c.http = srv.Client()
	var out bytes.Buffer
	term := terminal{in: bufio.NewReader(strings.NewReader("alice\np\nreason\nOK\n")), out: &out, password: func() (string, error) { return "private-password", nil }}
	cfg := config{Server: srv.URL, User: "guest"}
	path := filepath.Join(t.TempDir(), "config.json")
	if err = term.events(context.Background(), c, &cfg, path, []string{"AuthenticationRequested", "PrintJobs", "DialogRequest"}); err != nil {
		t.Fatal(err)
	}
	if cfg.Login != "alice" {
		t.Fatalf("login not saved: %+v", cfg)
	}
	if strings.Contains(out.String(), "private-password") {
		t.Fatal("password printed")
	}
	if len(requests) != 6 || !strings.Contains(requests[3], "PersonalAccount") || !strings.Contains(requests[5], "reason") {
		t.Fatalf("unexpected protocol calls: %v", len(requests))
	}
	saved, err := loadConfig(path)
	if err != nil || saved.Login != "alice" {
		t.Fatalf("saved config: %+v, %v", saved, err)
	}
}

func TestDefaultLoginFromConfig(t *testing.T) {
	for _, tc := range []struct{ name, clientUser, savedLogin, want string }{{"client identity", "alice", "", "alice"}, {"remembered login takes priority", "guest", "bob", "bob"}} {
		t.Run(tc.name, func(t *testing.T) {
			var request string
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, _ := io.ReadAll(r.Body)
				request = string(data)
				io.WriteString(w, response(`<struct><member><name>success</name><value><boolean>1</boolean></value></member></struct>`))
			}))
			defer server.Close()
			c, err := newClient(server.URL, tc.clientUser)
			if err != nil {
				t.Fatal(err)
			}
			c.http = server.Client()
			cfg := config{Server: server.URL, User: tc.clientUser, Login: tc.savedLogin}
			var output bytes.Buffer
			terminal := terminal{in: bufio.NewReader(strings.NewReader("\n")), out: &output, password: func() (string, error) { return "secret", nil }}
			if err := terminal.authenticate(context.Background(), c, &cfg, filepath.Join(t.TempDir(), "config.json")); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), "["+tc.want+"]") || !strings.Contains(request, "<string>"+tc.want+"</string>") || cfg.Login != tc.want {
				t.Fatalf("incorrect default login: %q, %+v", output.String(), cfg)
			}
		})
	}
}
