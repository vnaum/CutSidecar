package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPollAndAuthenticate(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		text := string(body)
		if r.URL.Path != "/rpc/clients/xmlrpc" || !strings.Contains(text, "Guest-User") {
			t.Errorf("unexpected request: %s %s", r.URL.Path, text)
		}
		w.Header().Set("Content-Type", "text/xml")
		switch {
		case strings.Contains(text, "client.getPendingActions"):
			io.WriteString(w, `<?xml version="1.0"?><methodResponse><params><param><value><array><data><value><string>AuthenticationRequested</string></value></data></array></value></param></params></methodResponse>`)
		case strings.Contains(text, "client.authenticateUser"):
			if !strings.Contains(text, "alice") || !strings.Contains(text, "secret") {
				t.Error("missing credentials")
			}
			io.WriteString(w, `<?xml version="1.0"?><methodResponse><params><param><value><struct><member><name>success</name><value><boolean>1</boolean></value></member><member><name>realname</name><value><string>Alice</string></value></member></struct></value></param></params></methodResponse>`)
		default:
			t.Error("unknown method")
		}
	}))
	defer s.Close()
	c, err := newClient(s.URL, "Guest-User")
	if err != nil {
		t.Fatal(err)
	}
	c.http = s.Client()
	actions, err := c.poll(context.Background())
	if err != nil || len(actions) != 1 || actions[0] != "AuthenticationRequested" {
		t.Fatalf("actions=%v err=%v", actions, err)
	}
	result, err := c.authenticate(context.Background(), "alice", "secret", 300)
	if err != nil || !result.Success || result.RealName != "Alice" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}
func TestRejectInsecureURL(t *testing.T) {
	for _, u := range []string{"http://example.com", "https://u:p@example.com", "https://example.com/path"} {
		if _, err := newClient(u, "guest"); err == nil {
			t.Errorf("accepted %q", u)
		}
	}
}
func TestRejectRedirect(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/", http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	c, err := newClient(s.URL, "guest")
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = s.Client().Transport
	if _, err = c.poll(context.Background()); err == nil {
		t.Fatal("accepted redirect")
	}
}

func TestPing(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), "client.ping") {
			t.Errorf("unexpected request: %s", body)
		}
		io.WriteString(w, `<?xml version="1.0"?><methodResponse><params><param><value><boolean>1</boolean></value></param></params></methodResponse>`)
	}))
	defer server.Close()
	c, err := newClient(server.URL, "guest")
	if err != nil {
		t.Fatal(err)
	}
	c.http = server.Client()
	if err = c.ping(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestStartupAuthentication(t *testing.T) {
	for _, tc := range []struct {
		name         string
		global, user bool
		want         bool
	}{{"both enabled", true, true, true}, {"user already authenticated", true, false, false}, {"startup popup disabled", false, true, false}} {
		t.Run(tc.name, func(t *testing.T) {
			boolean := func(v bool) string {
				if v {
					return "1"
				}
				return "0"
			}
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, _ := io.ReadAll(r.Body)
				var field string
				var value bool
				switch {
				case strings.Contains(string(data), "client.getGlobalConfig"):
					field = "auth-popup-on-startup"
					value = tc.global
				case strings.Contains(string(data), "client.getUserConfig"):
					field = "conf.unauthenticated-user"
					value = tc.user
				default:
					t.Errorf("unexpected request: %s", data)
					return
				}
				io.WriteString(w, `<?xml version="1.0"?><methodResponse><params><param><value><struct><member><name>`+field+`</name><value><boolean>`+boolean(value)+`</boolean></value></member></struct></value></param></params></methodResponse>`)
			}))
			defer s.Close()
			c, err := newClient(s.URL, "Guest-User")
			if err != nil {
				t.Fatal(err)
			}
			c.http = s.Client()
			got, err := c.startupAuthentication(context.Background())
			if err != nil || got != tc.want {
				t.Fatalf("got %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}
