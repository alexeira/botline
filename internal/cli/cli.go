package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/report"
	"github.com/alexeira/botline/internal/server"
	"github.com/alexeira/botline/internal/store"
)

const Usage = `botline: send text to your bots from a Rex panel, and let bots report back.

Usage:
  botline [--panel ID] [--bots PATH] [--state DIR] [--target BLOCK] [text...]
      Open the panel. Text comes from the arguments or stdin.
  botline reply --id ID --bot BOT [--text TEXT] [--reply-id KEY]
      Add a bot's answer to a message. Without --text, read it from stdin.
      A retry with the same --reply-id is shown once.
  botline step --id ID --bot BOT --step STEP --status STATUS [--title TITLE]
      Report a step. STATUS is one of: ` + report.StatusList + `.
  botline init [--bots PATH] [--id ID] [--name NAME] [--color #RRGGBB] [--url URL]
               [--key-stdin] [--listen IP[:PORT]] [--show-token] [--force]
      Set up your bot: asks for what the flags leave out, writes bots.json
      (mode 600), and can set up the reply server for a bot on another machine.
  botline rex install [--print] [--key KEY]
      Write the Rex action and add it to Rex's init.lua. --print changes nothing.
  botline doctor [--bots PATH]
      Check Rex, the config files, the reply server and the clipboard.
  botline --version
      Print the version.
  botline serve --init --listen HOST:PORT
      Write ~/.config/botline/server.json with a new token (mode 600).
  botline serve
      Accept replies and steps over HTTP from bots on another machine.

reply, step and serve take --state DIR (default ~/.local/state/botline).
An open panel also serves when server.json exists.
`

func IsCommand(name string) bool {
	switch name {
	case "reply", "step", "serve", "init", "rex", "doctor", "help", "-h", "--help":
		return true
	}
	return false
}

func Run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, Usage)
		return 2
	}
	var err error
	switch args[0] {
	case "reply":
		err = reply(args[1:], stdin)
	case "step":
		err = step(args[1:])
	case "serve":
		err = serve(args[1:], stderr)
	case "init":
		err = initCmd(args[1:], stdin, stdout)
	case "rex":
		err = rexCmd(args[1:], stdout)
	case "doctor":
		err = doctorCmd(args[1:], stdout)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, Usage)
		return 0
	default:
		err = fmt.Errorf("unknown command %q (try: botline help)", args[0])
	}
	if err != nil {
		if !errors.Is(err, errDoctorFailed) {
			fmt.Fprintln(stderr, "botline:", err)
		}
		return 1
	}
	return 0
}

type common struct {
	fs    *flag.FlagSet
	state *string
	id    *string
	bot   *string
}

func newFlags(name string) common {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return common{
		fs:    fs,
		state: fs.String("state", "", "state directory"),
		id:    fs.String("id", "", "message id, from the webhook payload"),
		bot:   fs.String("bot", "", "the bot that answers or works"),
	}
}

func (c common) parse(args []string) error {
	if err := c.fs.Parse(args); err != nil {
		return err
	}
	switch {
	case c.fs.NArg() > 0:
		return fmt.Errorf("unexpected argument %q (use --text)", c.fs.Arg(0))
	case *c.id == "":
		return errors.New("--id is required")
	case *c.bot == "":
		return errors.New("--bot is required")
	}
	return nil
}

func (c common) open() (*store.Store, error) {
	dir := *c.state
	if dir == "" {
		d, err := DefaultStateDir()
		if err != nil {
			return nil, err
		}
		dir = d
	}
	return store.Open(filepath.Join(dir, "events.db"))
}

const maxStdin = 1 << 20

func reply(args []string, stdin io.Reader) error {
	c := newFlags("reply")
	text := c.fs.String("text", "", "the answer; read from stdin when missing")
	key := c.fs.String("reply-id", "", "a key that makes a retried answer count once")
	if err := c.parse(args); err != nil {
		return err
	}
	if *text == "" {
		data, err := io.ReadAll(io.LimitReader(stdin, maxStdin+1))
		if err != nil {
			return err
		}
		if len(data) > maxStdin {
			return fmt.Errorf("the answer on stdin is over %d MiB", maxStdin>>20)
		}
		*text = string(data)
	}
	s, err := c.open()
	if err != nil {
		return err
	}
	defer s.Close()
	return report.Reply(s, *c.id, *c.bot, *text, *key)
}

func step(args []string) error {
	c := newFlags("step")
	id := c.fs.String("step", "", "step id; the same id updates the step")
	title := c.fs.String("title", "", "what the step does; needed the first time")
	status := c.fs.String("status", "", "one of: "+report.StatusList)
	if err := c.parse(args); err != nil {
		return err
	}
	if *id == "" {
		return errors.New("--step is required")
	}
	s, err := c.open()
	if err != nil {
		return err
	}
	defer s.Close()
	return report.Step(s, *c.id, *c.bot, *id, *title, *status)
}

func serve(args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	state := fs.String("state", "", "state directory")
	initCfg := fs.Bool("init", false, "write server.json with a new token")
	listen := fs.String("listen", "", "with --init: one address and port, such as this machine's Tailscale IP")
	if err := fs.Parse(args); err != nil {
		return err
	}
	path, err := config.DefaultServerPath()
	if err != nil {
		return err
	}
	if *initCfg {
		if err := config.InitServer(path, *listen); err != nil {
			return err
		}
		fmt.Fprintf(stderr, "wrote %s (mode 600). Give the bot the URL http://%s and the token in that file.\n", path, *listen)
		return nil
	}
	cfg, err := config.LoadServer(path)
	if err != nil {
		return fmt.Errorf("%w (run: botline serve --init --listen HOST:PORT)", err)
	}
	c := common{state: state}
	s, err := c.open()
	if err != nil {
		return err
	}
	defer s.Close()
	srv, ln, err := server.Listen(s, cfg)
	if err != nil {
		return err
	}
	fmt.Fprintf(stderr, "serving replies on %s\n", server.URL(cfg))
	return srv.Serve(ln)
}

func DefaultStateDir() (string, error) {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "botline"), nil
}
