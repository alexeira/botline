package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/alexeira/botline/internal/config"

	"github.com/alexeira/botline/internal/report"
	"github.com/alexeira/botline/internal/store"
)

const maxBody = 1 << 20

type replyBody struct {
	ID      string `json:"id"`
	Bot     string `json:"bot"`
	Text    string `json:"text"`
	ReplyID string `json:"reply_id"`
}

type stepBody struct {
	ID     string `json:"id"`
	Bot    string `json:"bot"`
	Step   string `json:"step"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// Handler accepts only answers and steps for messages that already exist.
// It is the whole surface a remote bot gets: nothing here reaches a terminal.
func Handler(s *store.Store, token string) http.Handler {
	mux := http.NewServeMux()
	if token == "" {
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			fail(w, http.StatusServiceUnavailable, "server has no token")
		})
		return mux
	}
	mux.HandleFunc("/v1/ping", guard(token, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true,"app":"botline"}` + "\n"))
	}))
	mux.HandleFunc("/v1/reply", guard(token, func(w http.ResponseWriter, r *http.Request) {
		var b replyBody
		if decode(w, r, &b) {
			respond(w, report.Reply(s, b.ID, b.Bot, b.Text, b.ReplyID))
		}
	}))
	mux.HandleFunc("/v1/step", guard(token, func(w http.ResponseWriter, r *http.Request) {
		var b stepBody
		if decode(w, r, &b) {
			respond(w, report.Step(s, b.ID, b.Bot, b.Step, b.Title, b.Status))
		}
	}))
	return mux
}

func guard(token string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			fail(w, http.StatusUnauthorized, "missing or wrong token")
			return
		}
		if r.Method != http.MethodPost {
			fail(w, http.StatusMethodNotAllowed, "use POST")
			return
		}
		next(w, r)
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil && dec.More() {
		err = errors.New("data after the JSON object")
	}
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "body over 1 MiB")
		} else {
			fail(w, http.StatusBadRequest, "bad JSON: "+err.Error())
		}
		return false
	}
	return true
}

func respond(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}` + "\n"))
	case errors.Is(err, store.ErrUnknownMessage):
		fail(w, http.StatusNotFound, err.Error())
	case errors.Is(err, report.ErrInvalid):
		fail(w, http.StatusBadRequest, err.Error())
	default:
		fail(w, http.StatusInternalServerError, "could not write the event")
	}
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func Listen(s *store.Store, cfg config.Server) (*http.Server, net.Listener, error) {
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return nil, nil, err
	}
	srv := &http.Server{
		Handler:           Handler(s, cfg.Token.Reveal()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
	}
	return srv, ln, nil
}

func URL(cfg config.Server) string { return "http://" + cfg.Listen }

// Ping reports whether a botline answers at the configured address, so a
// panel can tell another panel's server from some other program on the port.
func Ping(cfg config.Server) bool {
	req, err := http.NewRequest(http.MethodPost, URL(cfg)+"/v1/ping", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token.Reveal())
	resp, err := (&http.Client{Timeout: 2 * time.Second}).Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	return resp.StatusCode == http.StatusOK && strings.Contains(string(body), `"app":"botline"`)
}
