package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
)

var ErrOpenPermissions = errors.New("config file must have mode 600")

type Secret string

func (Secret) String() string               { return "[hidden]" }
func (Secret) GoString() string             { return "[hidden]" }
func (Secret) MarshalJSON() ([]byte, error) { return []byte(`"[hidden]"`), nil }
func (s Secret) Reveal() string             { return string(s) }

type Bot struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Color      string `json:"color"`
	WebhookURL string `json:"webhook_url"`
	Key        Secret `json:"key"`
	Via        string `json:"via,omitempty"`
}

func (b *Bot) UnmarshalJSON(data []byte) error {
	var raw struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Color      string `json:"color"`
		WebhookURL string `json:"webhook_url"`
		Key        string `json:"key"`
		Via        string `json:"via"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*b = Bot{ID: raw.ID, Name: raw.Name, Color: raw.Color, WebhookURL: raw.WebhookURL, Key: Secret(raw.Key), Via: raw.Via}
	return nil
}

func DefaultPath() (string, error) {
	dir, err := configHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "botline", "bots.json"), nil
}

func configHome() (string, error) {
	if d := os.Getenv("XDG_CONFIG_HOME"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config"), nil
}

// readPrivate reads a file only if nobody but its owner can read it. The
// mode is checked on the open handle, so the file read is the file checked.
func readPrivate(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return nil, fmt.Errorf("%w: %s is %o (fix it with chmod 600)", ErrOpenPermissions, path, perm)
	}
	return io.ReadAll(f)
}

// CheckWebhook refuses a webhook that would carry the key in clear text
// outside this machine.
func CheckWebhook(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Hostname() == "" {
		return errors.New("webhook_url has no host")
	}
	if u.Scheme == "https" {
		return nil
	}
	if ip := net.ParseIP(u.Hostname()); u.Scheme == "http" && (u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()) {
		return nil
	}
	return errors.New("webhook_url must use https (plain http only for localhost)")
}

func Load(path string) ([]Bot, error) {
	data, err := readPrivate(path)
	if err != nil {
		return nil, err
	}
	var bots []Bot
	if err := json.Unmarshal(data, &bots); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	byID := map[string]Bot{}
	for i, b := range bots {
		switch {
		case b.ID == "":
			return nil, fmt.Errorf("%s: bot %d has no id", path, i)
		case byID[b.ID].ID != "":
			return nil, fmt.Errorf("%s: duplicate id %q", path, b.ID)
		case b.Via == "" && b.WebhookURL == "":
			return nil, fmt.Errorf("%s: bot %q has no webhook_url", path, b.ID)
		case b.Via == "" && b.Key == "":
			return nil, fmt.Errorf("%s: bot %q has no key", path, b.ID)
		}
		if b.Via == "" {
			if err := CheckWebhook(b.WebhookURL); err != nil {
				return nil, fmt.Errorf("%s: bot %q: %w", path, b.ID, err)
			}
		}
		byID[b.ID] = b
		if bots[i].Name == "" {
			bots[i].Name = b.ID
		}
	}
	used := map[string]bool{}
	for _, b := range bots {
		used[b.Color] = b.Color != ""
	}
	for i, b := range bots {
		if b.Via != "" {
			parent := byID[b.Via]
			if parent.ID == "" || parent.Via != "" {
				return nil, fmt.Errorf("%s: bot %q has via %q, which is not a bot with a webhook", path, b.ID, b.Via)
			}
			bots[i].WebhookURL, bots[i].Key = parent.WebhookURL, parent.Key
		}
		if b.Color == "" {
			bots[i].Color = freeColor(b.ID, used)
			used[bots[i].Color] = true
		}
	}
	if len(bots) == 0 {
		return nil, fmt.Errorf("%s: no bots", path)
	}
	return bots, nil
}

var palette = []string{
	"#FFC799", "#99FFE4", "#FF8080", "#A6E3A1", "#89B4FA", "#F5C2E7", "#F9E2AF", "#CBA6F7",
	"#94E2D5", "#FAB387", "#74C7EC", "#EBA0AC", "#B4BEFE", "#F38BA8", "#A3BE8C", "#D08770",
}

func ColorFor(id string) string {
	h := fnv.New32a()
	h.Write([]byte(id))
	return palette[h.Sum32()%uint32(len(palette))]
}

func freeColor(id string, used map[string]bool) string {
	start := ColorFor(id)
	i := 0
	for j, c := range palette {
		if c == start {
			i = j
		}
	}
	for k := range palette {
		if c := palette[(i+k)%len(palette)]; !used[c] {
			return c
		}
	}
	return start
}
