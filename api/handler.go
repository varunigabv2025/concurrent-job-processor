package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/varunigabv2025/concurrent-job-processor/models"
	"github.com/varunigabv2025/concurrent-job-processor/worker"
)

func send(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func problem(w http.ResponseWriter, status int, message string) {
	send(w, status, map[string]string{"error": message})
}

func New(p *worker.Pool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/jobs", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "POST":
			submit(w, r, p)
		case "GET":
			send(w, 200, p.All())
		default:
			w.Header().Set("Allow", "GET, POST")
			problem(w, 405, "use GET or POST")
		}
	})
	get := func(pattern string, handler http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "GET" {
				w.Header().Set("Allow", "GET")
				problem(w, 405, "use GET")
				return
			}
			handler(w, r)
		})
	}
	get("/jobs/{id}", func(w http.ResponseWriter, r *http.Request) {
		j, ok := p.Get(r.PathValue("id"))
		if !ok {
			problem(w, 404, "job not found")
			return
		}
		send(w, 200, j)
	})
	get("/health", func(w http.ResponseWriter, r *http.Request) {
		send(w, 200, map[string]string{"status": "ok"})
	})
	get("/workers", func(w http.ResponseWriter, r *http.Request) {
		send(w, 200, p.Workers())
	})
	get("/stats", func(w http.ResponseWriter, r *http.Request) {
		stats := map[string]int{"Pending": 0, "Processing": 0, "Completed": 0,
			"Failed": 0, "total": 0, "retries": 0, "max_attempts": p.MaxAttempts()}
		for _, j := range p.All() {
			stats[string(j.Status)]++
			stats["total"]++
			stats["retries"] += j.Retries
		}
		send(w, 200, stats)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		problem(w, 404, "route not found")
	})
	return mux
}

func submit(w http.ResponseWriter, r *http.Request, p *worker.Pool) {
	kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || kind != "application/json" {
		problem(w, 415, "send application/json")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32768))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			problem(w, 413, "body exceeds 32 KiB")
		} else {
			problem(w, 400, "cannot read body")
		}
		return
	}
	var req models.Request
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		problem(w, 400, "expected one JSON object with type, payload and optional integer fail_first")
		return
	}
	j, err := p.Submit(req)
	if err != nil {
		switch err {
		case worker.ErrFull:
			w.Header().Set("Retry-After", "1")
			problem(w, 429, err.Error())
		case worker.ErrClosed:
			problem(w, 503, err.Error())
		default:
			problem(w, 400, err.Error())
		}
		return
	}
	w.Header().Set("Location", "/jobs/"+j.ID)
	send(w, 202, j)
}
