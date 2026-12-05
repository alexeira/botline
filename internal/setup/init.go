package setup

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/server"
)

type InitOptions struct {
	BotsPath   string
	ServerPath string

	ID, Name, Color, URL string
	// KeyStdin reads the key as one line from In instead of asking for it.
	KeyStdin bool
	// Listen is an IP or IP:port for the reply server; it answers the
	// "another machine" question without asking.
	Listen    string
	Force     bool
	ShowToken bool

	// Interactive allows prompts. Without it a missing value is an error.
	Interactive bool
	In          io.Reader
	Out         io.Writer
	// ReadSecret reads a line without echo. When nil the key is read from In.
	ReadSecret func(prompt string) (string, error)
	Addrs      func() ([]net.Addr, error)
}

var colorPattern = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

type botEntry struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Color      string `json:"color,omitempty"`
	WebhookURL string `json:"webhook_url"`
	Key        string `json:"key"`
	Via        string `json:"via,omitempty"`
}

func Init(o InitOptions) error {
	if o.Addrs == nil {
		o.Addrs = net.InterfaceAddrs
	}
	if !o.Force && exists(o.BotsPath) {
		return fmt.Errorf("%s already exists; pass --force to replace it", o.BotsPath)
	}
	if o.Color != "" && !colorPattern.MatchString(o.Color) {
		return fmt.Errorf("--color: %q is not a color; use #RRGGBB", o.Color)
	}
	if o.Listen != "" {
		if _, err := listenAddr(o.Listen); err != nil {
			return fmt.Errorf("--listen: %w", err)
		}
	}
	in := bufio.NewReader(o.In)
	p := prompter{in: in, out: o.Out, interactive: o.Interactive}

	id, err := p.value("Bot id", o.ID, "grok", "--id", func(s string) error {
		if !idPattern.MatchString(s) {
			return errors.New("use letters, digits, '.', '_' or '-'")
		}
		return nil
	})
	if err != nil {
		return err
	}
	name, err := p.value("Display name", o.Name, id, "--name", nil)
	if err != nil {
		return err
	}
	url, err := p.value("Webhook URL", o.URL, "", "--url", config.CheckWebhook)
	if err != nil {
		return err
	}
	key, err := o.readKey(in)
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent([]botEntry{{ID: id, Name: name, Color: o.Color, WebhookURL: url, Key: key}}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(o.BotsPath), 0o700); err != nil {
		return err
	}
	if err := writeAtomic(o.BotsPath, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if _, err := config.Load(o.BotsPath); err != nil {
		return fmt.Errorf("wrote %s but it does not load: %w", o.BotsPath, err)
	}
	fmt.Fprintf(o.Out, "Wrote %s (mode 600).\n", o.BotsPath)

	return o.setupServer(p)
}

func (o InitOptions) readKey(in *bufio.Reader) (string, error) {
	var key string
	switch {
	case o.KeyStdin:
		line, err := in.ReadString('\n')
		if err != nil && line == "" {
			return "", errors.New("--key-stdin: no key on stdin")
		}
		key = line
	case o.Interactive:
		var err error
		if o.ReadSecret != nil {
			key, err = o.ReadSecret("Key (hidden): ")
		} else {
			fmt.Fprint(o.Out, "Key: ")
			key, err = in.ReadString('\n')
		}
		if err != nil && key == "" {
			return "", err
		}
	default:
		return "", errors.New("the key is missing: use --key-stdin, or run botline init in a terminal")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", errors.New("the key is empty")
	}
	return key, nil
}

func (o InitOptions) setupServer(p prompter) error {
	listen := o.Listen
	if listen == "" {
		if !o.Interactive {
			return nil
		}
		yes, err := p.confirm("Does the bot run on another machine (it then needs the reply server)")
		if err != nil || !yes {
			return err
		}
		if listen, err = o.pickAddress(p); err != nil || listen == "" {
			return err
		}
	}
	listen, err := listenAddr(listen)
	if err != nil {
		return err
	}
	if exists(o.ServerPath) {
		cfg, err := config.LoadServer(o.ServerPath)
		if err != nil {
			return fmt.Errorf("%s exists but does not load: %w", o.ServerPath, err)
		}
		fmt.Fprintf(o.Out, "%s already exists; kept it. Reply URL: %s\nDelete the file and run init again to make a new token.\n", o.ServerPath, server.URL(cfg))
		return nil
	}
	token, err := config.InitServerToken(o.ServerPath, listen)
	if err != nil {
		return err
	}
	fmt.Fprintf(o.Out, "Wrote %s (mode 600).\nReply URL: http://%s\n", o.ServerPath, listen)
	if o.ShowToken {
		fmt.Fprintf(o.Out, "Token: %s\n", token)
		fmt.Fprintln(o.Out, "Give the bot the token as a secret. Do not paste it in a chat.")
	} else {
		fmt.Fprintf(o.Out, "The token is in %s. Give it to the bot as a secret; do not paste it in a chat.\n", o.ServerPath)
	}
	return nil
}

// pickAddress lists the addresses the reply server can use and asks for one.
func (o InitOptions) pickAddress(p prompter) (string, error) {
	addrs, err := o.Addrs()
	if err != nil {
		return "", err
	}
	list := candidates(addrs)
	if len(list) == 0 {
		fmt.Fprintln(o.Out, "No Tailscale or private address found on this machine. Start Tailscale, then run: botline serve --init --listen <ip>:7298")
		return "", nil
	}
	fmt.Fprintln(o.Out, "Addresses the reply server can listen on:")
	for i, c := range list {
		fmt.Fprintf(o.Out, "  %d) %s (%s)\n", i+1, c.IP, c.Label)
	}
	for {
		fmt.Fprint(o.Out, "Pick one [1]: ")
		line, err := p.line()
		if err != nil {
			return "", err
		}
		if line == "" {
			line = "1"
		}
		if n, err := strconv.Atoi(line); err == nil && n >= 1 && n <= len(list) {
			return list[n-1].IP, nil
		}
		fmt.Fprintln(o.Out, "Type a number from the list.")
	}
}

type prompter struct {
	in          *bufio.Reader
	out         io.Writer
	interactive bool
}

func (p prompter) line() (string, error) {
	s, err := p.in.ReadString('\n')
	if err != nil && s == "" {
		return "", err
	}
	return strings.TrimSpace(s), nil
}

// value returns preset when given (after validating it), asks for it on a
// terminal, and otherwise reports which flag is missing.
func (p prompter) value(label, preset, def, flagName string, check func(string) error) (string, error) {
	if preset != "" {
		if check != nil {
			if err := check(preset); err != nil {
				return "", fmt.Errorf("%s: %w", flagName, err)
			}
		}
		return preset, nil
	}
	if !p.interactive {
		if def != "" {
			return def, nil
		}
		return "", fmt.Errorf("%s is required when botline init does not run in a terminal", flagName)
	}
	for {
		if def != "" {
			fmt.Fprintf(p.out, "%s [%s]: ", label, def)
		} else {
			fmt.Fprintf(p.out, "%s: ", label)
		}
		s, err := p.line()
		if err != nil {
			return "", err
		}
		if s == "" {
			s = def
		}
		if s == "" {
			continue
		}
		if check != nil {
			if err := check(s); err != nil {
				fmt.Fprintln(p.out, "  ", err)
				continue
			}
		}
		return s, nil
	}
}

func (p prompter) confirm(question string) (bool, error) {
	fmt.Fprintf(p.out, "%s? [y/N]: ", question)
	s, err := p.line()
	if err != nil {
		return false, err
	}
	s = strings.ToLower(s)
	return s == "y" || s == "yes", nil
}
