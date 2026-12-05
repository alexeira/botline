package webhook

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/alexeira/botline/internal/config"
)

func TestSendPostsPayloadWithBearer(t *testing.T) {
	var got Payload
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("content-type %q", r.Header.Get("Content-Type"))
		}
		json.NewDecoder(r.Body).Decode(&got)
	}))
	defer srv.Close()

	bot := config.Bot{ID: "g1", WebhookURL: srv.URL, Key: "sk-1"}
	p := Payload{ID: "m1", Bot: "tester", Text: "hello", Note: "n @Reviewer", Mentions: []string{"reviewer-id"}, Origin: Origin{Host: "h", Session: "s", Block: "b"}}
	if err := Send(context.Background(), srv.Client(), bot, p); err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer sk-1" {
		t.Fatalf("auth=%q", auth)
	}
	if !reflect.DeepEqual(got, p) {
		t.Fatalf("payload=%+v", got)
	}
}

func TestSendNon200IsAnErrorWithoutTheKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "out of service", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	err := Send(context.Background(), srv.Client(), config.Bot{ID: "g1", WebhookURL: srv.URL, Key: "sk-1"}, Payload{ID: "m1"})
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("err=%v", err)
	}
	if strings.Contains(err.Error(), "sk-1") {
		t.Fatal("key leaked in error")
	}
}

func TestTransportErrorHidesTheWebhookPath(t *testing.T) {
	bot := config.Bot{ID: "g1", WebhookURL: "http://127.0.0.1:1/hooks/SECRET-PATH", Key: "k"}
	err := Send(context.Background(), &http.Client{}, bot, Payload{ID: "m1"})
	if err == nil || strings.Contains(err.Error(), "SECRET-PATH") || !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Fatalf("err=%v", err)
	}
}
