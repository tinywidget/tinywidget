package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed page/*
var pages embed.FS

// pad builds the chosen app and tells the pages about it.
type pad struct {
	apps []app
	temp string

	mu      sync.Mutex
	status  status
	wasm    []byte        // the last build that worked
	changed chan struct{} // closed when status changes
	chosen  chan int
}

// status is what a page has to know.
type status struct {
	Apps     []string  `json:"apps"`
	App      int       `json:"app"`
	Version  int       `json:"version"` // of the program, 0 for none yet
	Building bool      `json:"building"`
	Took     int       `json:"took"` // ms
	Problems []problem `json:"problems"`
}

func newPad(apps []app, temp string) *pad {
	p := &pad{apps: apps, temp: temp, changed: make(chan struct{}), chosen: make(chan int, 1)}
	for _, a := range apps {
		p.status.Apps = append(p.status.Apps, a.Name)
	}
	return p
}

func (p *pad) update(f func(s *status)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	f(&p.status)
	close(p.changed)
	p.changed = make(chan struct{})
}

// work builds at the start and after each change, until ctx ends.
func (p *pad) work(ctx context.Context, every time.Duration) {
	at := 0
	var dirs, files []string
	before := ""
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for first := true; ; first = false {
		if !first {
			select {
			case <-ctx.Done():
				return
			case at = <-p.chosen:
			case <-ticker.C:
				now := state(dirs, files)
				if now == before {
					continue
				}
				// An editor may write in several steps.
				time.Sleep(30 * time.Millisecond)
				if now != state(dirs, files) {
					continue
				}
			}
		}
		// Look at the files first: what changes during the build is built again.
		dirs, files = folders(p.apps[at])
		before = state(dirs, files)
		p.build(at)
	}
}

func (p *pad) build(at int) {
	p.update(func(s *status) {
		if s.App != at { // don't leave the other app on the page
			s.App, s.Version, s.Problems = at, 0, nil
			p.wasm = nil
		}
		s.Building = true
	})
	start := time.Now()
	out := filepath.Join(p.temp, "app.wasm")
	wrong, err := build(p.apps[at], p.temp, out)
	var wasm []byte
	if err == nil && len(wrong) == 0 {
		wasm, err = os.ReadFile(out)
	}
	if err != nil {
		wrong = []problem{{Text: err.Error()}}
	}
	took := int(time.Since(start).Milliseconds())
	p.update(func(s *status) {
		s.Building, s.Took, s.Problems = false, took, wrong
		if wasm != nil {
			p.wasm = wasm
			s.Version = int(start.UnixMilli()) // also new for a page from before a restart
		}
	})
	if len(wrong) > 0 {
		fmt.Printf("%s: %d problems\n", p.apps[at].Name, len(wrong))
	} else {
		fmt.Printf("%s: built in %d ms\n", p.apps[at].Name, took)
	}
}

func (p *pad) handler() http.Handler {
	mux := http.NewServeMux()
	page := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, pages, "page/"+name) }
	}
	mux.HandleFunc("GET /{$}", page("pad.html"))
	mux.HandleFunc("GET /app", page("app.html"))
	mux.HandleFunc("GET /wasm_exec.js", func(w http.ResponseWriter, r *http.Request) {
		root, err := goCommand("", "env", "GOROOT").Output()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		http.ServeFile(w, r, filepath.Join(strings.TrimSpace(string(root)), "lib", "wasm", "wasm_exec.js"))
	})
	mux.HandleFunc("GET /app.wasm", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		wasm := p.wasm
		p.mu.Unlock()
		if wasm == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/wasm")
		w.Write(wasm)
	})
	mux.HandleFunc("GET /events", p.events)
	mux.HandleFunc("POST /choose", func(w http.ResponseWriter, r *http.Request) {
		n, err := strconv.Atoi(r.FormValue("app"))
		if err != nil || n < 0 || n >= len(p.apps) {
			http.Error(w, "no such app", http.StatusBadRequest)
			return
		}
		select {
		case <-p.chosen: // it hasn't been built yet
		default:
		}
		select {
		case p.chosen <- n:
		default:
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Another website could point its name at this computer and read along.
		if host, _, err := net.SplitHostPort(r.Host); err != nil || host != "localhost" && net.ParseIP(host) == nil {
			http.Error(w, "use localhost", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

// events sends the status after each change.
func (p *pad) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	for {
		p.mu.Lock()
		text, _ := json.Marshal(p.status)
		changed := p.changed
		p.mu.Unlock()
		fmt.Fprintf(w, "data: %s\n\n", text)
		if http.NewResponseController(w).Flush() != nil {
			return
		}
		select {
		case <-changed:
		case <-r.Context().Done():
			return
		}
	}
}
