package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/varunigabv2025/concurrent-job-processor/models"
	"github.com/varunigabv2025/concurrent-job-processor/worker"
)

func TestRoutes(t *testing.T) {
	p, err := worker.New(1, 4, 2, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Shutdown(context.Background())
	h := New(p)
	call := func(method, path, body string, status int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || !json.Valid(w.Body.Bytes()) || w.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		if status >= 400 && !strings.Contains(w.Body.String(), "\"error\"") {
			t.Error("missing error")
		}
		return w.Body.Bytes()
	}
	call("GET", "/health", "", 200)
	call("GET", "/jobs/missing", "", 404)
	call("DELETE", "/jobs", "", 405)
	call("POST", "/jobs", "", 415)
	call("POST", "/jobs", strings.Repeat("a", 32769), 413)
	for _, body := range []string{
		"{", "{} {}", `{"type":"bad","payload":"ok"}`,
		`{"type":"reverse","payload":" "}`,
		`{"type":"reverse","payload":"x","fail_first":4}`,
		`{"type":"reverse","payload":"x","fail_first":-1}`,
		`{"type":"reverse","payload":"x","extra":1}`,
		`{"type":"reverse","payload":"` + strings.Repeat("x", 4097) + `"}`,
	} {
		call("POST", "/jobs", body, 400)
	}
	valid := `{"type":"reverse","payload":"abc","fail_first":1}`
	var j models.Job
	if json.Unmarshal(call("POST", "/jobs", valid, 202), &j) != nil || j.ID == "" || j.Status != models.Pending {
		t.Fatal(j)
	}
	p.Shutdown(context.Background())
	if json.Unmarshal(call("GET", "/jobs/"+j.ID, "", 200), &j) != nil || j.Result != "cba" || j.Status != models.Completed {
		t.Fatal(j)
	}
	var stats map[string]int
	if json.Unmarshal(call("GET", "/stats", "", 200), &stats) != nil || stats["Completed"] != 1 || stats["retries"] != 1 {
		t.Fatal(stats)
	}
	call("GET", "/workers", "", 200)
	call("GET", "/jobs", "", 200)
	call("POST", "/jobs", valid, 503)
}
