package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"golang.org/x/term"

	"github.com/alexeira/botline/internal/clipwatch"
	"github.com/alexeira/botline/internal/config"
	"github.com/alexeira/botline/internal/setup"
)

var errDoctorFailed = errors.New("")

func quietFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func initCmd(args []string, stdin io.Reader, stdout io.Writer) error {
	fs := quietFlags("init")
	bots := fs.String("bots", "", "where to write bots.json")
	id := fs.String("id", "", "bot id")
	name := fs.String("name", "", "display name")
	color := fs.String("color", "", "color as #RRGGBB")
	url := fs.String("url", "", "webhook URL")
	keyStdin := fs.Bool("key-stdin", false, "read the key from stdin")
	listen := fs.String("listen", "", "set up the reply server on this Tailscale or private IP (or IP:port)")
	force := fs.Bool("force", false, "replace an existing bots.json")
	showToken := fs.Bool("show-token", false, "print the new reply token once")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	botsPath := *bots
	if botsPath == "" {
		p, err := config.DefaultPath()
		if err != nil {
			return err
		}
		botsPath = p
	}
	serverPath, err := config.DefaultServerPath()
	if err != nil {
		return err
	}
	o := setup.InitOptions{
		BotsPath: botsPath, ServerPath: serverPath,
		ID: *id, Name: *name, Color: *color, URL: *url,
		KeyStdin: *keyStdin, Listen: *listen, Force: *force, ShowToken: *showToken,
		In: stdin, Out: stdout,
	}
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) && !*keyStdin {
		o.Interactive = true
		o.ReadSecret = func(prompt string) (string, error) {
			fmt.Fprint(stdout, prompt)
			b, err := term.ReadPassword(int(f.Fd()))
			fmt.Fprintln(stdout)
			return string(b), err
		}
	}
	return setup.Init(o)
}

func rexCmd(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] != "install" {
		return errors.New("usage: botline rex install [--print] [--key KEY]")
	}
	fs := quietFlags("rex install")
	key := fs.String("key", setup.DefaultKey, "key that opens the panel")
	print := fs.Bool("print", false, "show what would be written and change nothing")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	dir, initPath, err := setup.RexPaths(os.Getenv)
	if err != nil {
		return err
	}
	return setup.RexInstall(setup.RexInstallOptions{
		Key: *key, Print: *print, Dir: dir, InitPath: initPath,
		Rex: setup.FindRex(), Out: stdout,
	})
}

func doctorCmd(args []string, stdout io.Writer) error {
	fs := quietFlags("doctor")
	bots := fs.String("bots", "", "path to bots.json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	botsPath := *bots
	if botsPath == "" {
		p, err := config.DefaultPath()
		if err != nil {
			return err
		}
		botsPath = p
	}
	serverPath, err := config.DefaultServerPath()
	if err != nil {
		return err
	}
	dir, initPath, err := setup.RexPaths(os.Getenv)
	if err != nil {
		return err
	}
	ok := setup.Doctor(setup.DoctorOptions{
		BotsPath: botsPath, ServerPath: serverPath, Dir: dir, InitPath: initPath,
		Rex: setup.FindRex(), Backend: clipwatch.Backend, Out: stdout,
	})
	if !ok {
		return errDoctorFailed
	}
	return nil
}
