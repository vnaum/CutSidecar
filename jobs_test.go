package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func response(value string) string {
	return `<?xml version="1.0"?><methodResponse><params><param><value>` + value + `</value></param></params></methodResponse>`
}
func TestJobAndDialogProtocol(t *testing.T) {
	requests := make(chan string, 10)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body := string(b)
		requests <- body
		switch {
		case strings.Contains(body, "client.getPendingPrintJobs"):
			io.WriteString(w, response(`<array><data><value><struct><member><name>job.id</name><value><string>job1</string></value></member><member><name>job.doc-name</name><value><string>report</string></value></member><member><name>job.total-pages</name><value><int>3</int></value></member></struct></value></data></array>`))
		case strings.Contains(body, "client.getPrintJobPopupConfig"):
			io.WriteString(w, response(`<struct><member><name>print.conf.popup-type</name><value><string>Confirmation</string></value></member><member><name>print.conf.can-charge-to-personal</name><value><boolean>1</boolean></value></member></struct>`))
		case strings.Contains(body, "client.updatePendingPrintJob"):
			io.WriteString(w, response(`<array><data><value><boolean>1</boolean></value></data></array>`))
		case strings.Contains(body, "client.getClientDialogs"):
			io.WriteString(w, response(`<array><data><value><array><data><value><struct><member><name>type</name><value><string>ChoiceDialog</string></value></member><member><name>uniqueID</name><value><string>dialog1</string></value></member><member><name>choices</name><value><array><data><value><string>A</string></value><value><string>B</string></value></data></array></value></member></struct></value><value><struct><member><name>job.id</name><value><string>job1</string></value></member></struct></value></data></array></value></data></array>`))
		case strings.Contains(body, "client.setClientDialogResponse"):
			io.WriteString(w, response(`<boolean>1</boolean>`))
		default:
			t.Errorf("unknown request %s", body)
		}
	}))
	defer server.Close()
	c, err := newClient(server.URL, "guest")
	if err != nil {
		t.Fatal(err)
	}
	c.http = server.Client()
	ctx := context.Background()
	jobs, err := c.pendingJobs(ctx)
	if err != nil || len(jobs) != 1 || jobs[0].ID != "job1" || jobs[0].Pages != 3 {
		t.Fatalf("jobs=%+v err=%v", jobs, err)
	}
	cfg, err := c.popup(ctx, "job1")
	if err != nil || !cfg.supportsPersonal() {
		t.Fatalf("config=%+v err=%v", cfg, err)
	}
	if err = c.updateJob(ctx, "job1", false); err != nil {
		t.Fatal(err)
	}
	ds, err := c.pendingDialogs(ctx)
	if err != nil || len(ds) != 1 {
		t.Fatalf("dialogs=%+v err=%v", ds, err)
	}
	choices, err := stringList(ds[0].Request, "choices")
	if err != nil || len(choices) != 2 || choices[1] != "B" {
		t.Fatalf("choices=%v err=%v", choices, err)
	}
	if err = c.respondDialog(ctx, "job1", "dialog1", map[string]interface{}{"selected": "OK", "choice": "B"}); err != nil {
		t.Fatal(err)
	}
	close(requests)
	var all []string
	for req := range requests {
		all = append(all, req)
	}
	if !strings.Contains(all[2], "PersonalAccount") || !strings.Contains(all[4], "dialog1") || !strings.Contains(all[4], "choice") {
		t.Fatalf("incorrect requests: %s %s", all[2], all[4])
	}
}
func TestPersonalRequiresSafePopup(t *testing.T) {
	base := popupConfig{Type: "Confirmation", Personal: true}
	if !base.supportsPersonal() {
		t.Fatal("expected support")
	}
	for _, cfg := range []popupConfig{{Type: "Advanced", Personal: true}, {Type: "Confirmation"}, {Type: "Confirmation", Personal: true, List: true}, {Type: "Confirmation", Personal: true, Rate: true}} {
		if cfg.supportsPersonal() {
			t.Fatalf("unsafe config accepted: %+v", cfg)
		}
	}
}
