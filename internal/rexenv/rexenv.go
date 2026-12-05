package rexenv

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/alexeira/botline/internal/webhook"
)

func Origin(ctx context.Context) webhook.Origin {
	host, _ := os.Hostname()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "rex", "whoami", "--json").Output()
	return fromWhoami(out, host, os.Getenv("REX_BLOCK"))
}

// The bot reaches this Rex server over Tailscale, so the host it needs is the
// server's Tailscale name, not the machine's local hostname.
func fromWhoami(out []byte, host, block string) webhook.Origin {
	o := webhook.Origin{Host: host, Block: block}
	var who struct {
		SessionID string `json:"session_id"`
		BlockID   string `json:"block_id"`
		Tailscale struct {
			DNSName string `json:"dns_name"`
		} `json:"tailscale"`
	}
	if json.Unmarshal(out, &who) != nil {
		return o
	}
	o.Session = who.SessionID
	if who.BlockID != "" {
		o.Block = who.BlockID
	}
	if name := strings.TrimSuffix(who.Tailscale.DNSName, "."); name != "" {
		o.Host = name
	}
	return o
}
