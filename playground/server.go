package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/tinywidget/tinywidget/playground/prepare"
)

const (
	mostCode  = 1 << 20 // bytes in a request
	mostTime  = 5 * time.Minute
	buildPath = "/api/build"
)

// server builds with TinyGo what the page sends it:
//
//	POST /api/build {"board": "jc4880p443", "files": [{"name": "app.go", "text": "..."}]}
//
// Without a board, it builds for the browser. The answer is the program, or
// JSON with problems.
//
// It is for the person at this computer. It only answers pages that it served
// itself, so no other website can use it.
type server struct {
	tinygo *tinygo
	turn   chan struct{} // has room for one build, as each takes much memory
}

func newServer(t *tinygo) *server { return &server{tinygo: t, turn: make(chan struct{}, 1)} }

type buildRequest struct {
	Board string         `json:"board"`
	Files []prepare.File `json:"files"`
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "use POST", http.StatusMethodNotAllowed)
		return
	}
	if !ownPage(r) {
		http.Error(w, "only for the playground on this computer", http.StatusForbidden)
		return
	}
	var ask buildRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, mostCode)).Decode(&ask); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := checkFiles(ask.Files); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var b *board
	if ask.Board != "" {
		i := slices.IndexFunc(boards, func(b board) bool { return b.Name == ask.Board })
		if i < 0 {
			http.Error(w, "no such board", http.StatusBadRequest)
			return
		}
		b = &boards[i]
	}

	ctx, stop := context.WithTimeout(r.Context(), mostTime)
	defer stop()
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	case <-ctx.Done():
		return
	}
	program, problems, err := s.tinygo.build(ctx, b, ask.Files)
	switch {
	case r.Context().Err() != nil: // nobody waits any more
	case errors.Is(err, context.DeadlineExceeded):
		http.Error(w, "TinyGo took too long", http.StatusGatewayTimeout)
	case err != nil:
		log.Print(err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
	case len(problems) > 0:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		json.NewEncoder(w).Encode(map[string]any{"problems": problems})
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(program)
	}
}

// ownPage reports whether the request comes from a page of this server, under
// a name of this computer. Browsers always send Origin with a POST.
func ownPage(r *http.Request) bool {
	origin, err := url.Parse(r.Header.Get("Origin"))
	return err == nil && origin.Host != "" && origin.Host == r.Host && thisComputer(r.Host)
}

func thisComputer(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// checkFiles lets through only what can be the files of one package. The names
// become names on the disk.
func checkFiles(files []prepare.File) error {
	if len(files) == 0 || len(files) > 20 {
		return errors.New("send 1 to 20 files")
	}
	seen := map[string]bool{}
	for _, f := range files {
		name, ok := strings.CutSuffix(f.Name, ".go")
		if !ok || name == "" || len(name) > 60 || strings.ContainsFunc(name, notInName) {
			return errors.New("a file has a wrong name")
		}
		if seen[f.Name] || f.Name == prepare.MainFile {
			return errors.New("two files have the same name")
		}
		seen[f.Name] = true
	}
	return nil
}

const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_"

func notInName(r rune) bool { return !strings.ContainsRune(letters, r) }
