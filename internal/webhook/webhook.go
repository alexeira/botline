package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/alexeira/botline/internal/config"
)

type Origin struct {
	Host    string `json:"host"`
	Session string `json:"session"`
	Block   string `json:"block"`
}

type Payload struct {
	ID       string   `json:"id"`
	Bot      string   `json:"bot"`
	Text     string   `json:"text"`
	Note     string   `json:"note"`
	Mentions []string `json:"mentions"`
	Origin   Origin   `json:"origin"`
	ReplyURL string   `json:"reply_url,omitempty"`
}

// Send returns nil when the bot accepted the message. A 2xx means accepted,
// not answered: the answer arrives later through the terminal.
func Send(ctx context.Context, client *http.Client, bot config.Bot, p Payload) error {
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bot.WebhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bot.Key.Reveal())
	resp, err := client.Do(req)
	if err != nil {
		// A url.Error quotes the whole webhook URL, which can hold a secret.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("%s: %s: %w", bot.ID, req.URL.Host, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		return fmt.Errorf("%s: HTTP %d %s", bot.ID, resp.StatusCode, bytes.TrimSpace(msg))
	}
	return nil
}
