// Command fakebot is a fake bot webhook for testing botline without real bots.
// It answers 200 at once, then sends the reply to the panel with `rex send`.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/alexeira/botline/internal/inbound"
	"github.com/alexeira/botline/internal/webhook"
)

var botlineBin, stateDir string

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "address to listen on")
	key := flag.String("key", "fake-key", "bearer key the requests must carry")
	bot := flag.String("bot", "fakebot", "bot id written in the reply")
	delay := flag.Duration("delay", 2*time.Second, "wait before replying")
	mode := flag.String("mode", "paste", "how the reply reaches the panel: paste or keys (rex send), or cli (botline reply/step)")
	flag.StringVar(&botlineBin, "botline", "botline", "botline binary for -mode cli")
	flag.StringVar(&stateDir, "state", "", "state directory passed to botline in -mode cli")
	status := flag.Int("status", http.StatusOK, "HTTP status to answer with")
	dry := flag.Bool("dry", false, "print the rex send command instead of running it")
	steps := flag.Bool("steps", false, "send progress steps before the answer, as each mentioned bot")
	flag.Parse()

	http.HandleFunc("POST /", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+*key {
			log.Printf("401: wrong or missing bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var p webhook.Payload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil || p.ID == "" {
			http.Error(w, "bad payload", http.StatusBadRequest)
			return
		}
		log.Printf("got %s from %s/%s/%s: %q", p.ID, p.Origin.Host, p.Origin.Session, p.Origin.Block, p.Text)
		if *status != http.StatusOK {
			http.Error(w, "fakebot forced failure", *status)
			return
		}
		w.WriteHeader(http.StatusOK)
		go func() {
			if *steps {
				sendSteps(p, *delay, *mode, *dry)
			}
			reply(p, *bot, *delay, *mode, *dry)
		}()
	})
	log.Printf("fakebot on http://%s (mode %s, delay %s)", *addr, *mode, *delay)
	log.Fatal(http.ListenAndServe(*addr, nil))
}

func sendSteps(p webhook.Payload, delay time.Duration, mode string, dry bool) {
	bots := p.Mentions
	if len(bots) == 0 {
		bots = []string{"fakebot"}
	}
	for _, b := range bots {
		for i, title := range []string{"reading the message", "looking for context", "drafting"} {
			step := fmt.Sprint("p", i+1)
			send(p, inbound.Reply{ID: p.ID, Bot: b, Step: step, Title: title, Status: "running"}, delay/2, mode, dry)
			send(p, inbound.Reply{ID: p.ID, Bot: b, Step: step, Status: "done"}, delay/2, mode, dry)
		}
		send(p, inbound.Reply{ID: p.ID, Bot: b, Text: "Done, I checked what you asked. Fake reply from fakebot."}, delay/2, mode, dry)
	}
}

func reply(p webhook.Payload, bot string, delay time.Duration, mode string, dry bool) {
	send(p, inbound.Reply{ID: p.ID, Bot: bot, Text: answer(p)}, delay, mode, dry)
}

func send(p webhook.Payload, r inbound.Reply, delay time.Duration, mode string, dry bool) {
	time.Sleep(delay)
	if mode == "cli" {
		sendCLI(r)
		return
	}
	body, _ := json.Marshal(r)
	line := inbound.Prefix + string(body)
	var text string
	switch mode {
	case "keys":
		text = line + "\r"
	default:
		text = "\x1b[200~" + line + "\x1b[201~"
	}
	if p.Origin.Block == "" {
		log.Printf("%s: no origin.block, can't reply", p.ID)
		return
	}
	args := []string{"send", "-b", p.Origin.Block, text}
	if dry {
		fmt.Printf("rex send -b %s %q\n", p.Origin.Block, text)
		return
	}
	if out, err := exec.Command("rex", args...).CombinedOutput(); err != nil {
		log.Printf("%s: rex send failed: %v %s", p.ID, err, strings.TrimSpace(string(out)))
		return
	}
	log.Printf("%s: replied to %s", p.ID, p.Origin.Block)
}

func answer(p webhook.Payload) string {
	s := fmt.Sprintf("Received: %q.", p.Text)
	if p.Note != "" {
		s += fmt.Sprintf(" Note: %q.", p.Note)
	}
	return s + " This is a fake reply from fakebot."
}

func sendCLI(r inbound.Reply) {
	args := []string{"reply", "--id", r.ID, "--bot", r.Bot, "--text", r.Text}
	if r.IsStep() {
		args = []string{"step", "--id", r.ID, "--bot", r.Bot, "--step", r.Step, "--status", r.Status, "--title", r.Title}
	}
	if stateDir != "" {
		args = append(args, "--state", stateDir)
	}
	if out, err := exec.Command(botlineBin, args...).CombinedOutput(); err != nil {
		log.Printf("%s: botline %s failed: %v %s", r.ID, args[0], err, strings.TrimSpace(string(out)))
		return
	}
	log.Printf("%s: botline %s as %s", r.ID, args[0], r.Bot)
}
