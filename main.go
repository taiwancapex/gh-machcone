// gh machcone shows a map from machcone.taiwancapex.com in the terminal.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"time"
)

// Set by the linker when a release is built.
var version = "dev"

const site = "https://machcone.taiwancapex.com"

const usage = `Which packages build on your merged pull requests, what waits for you on
GitHub, and which open issue to take next. From machcone.taiwancapex.com.

Usage:
  gh machcone                 your own map
  gh machcone <username>      the map of an account
  gh machcone <owner/project> who had work merged in a project, and its packages
  gh machcone .               the same for the project in this folder

An address on github.com works too.

Flags:
  --web      open the page in the browser instead
  --card     print the Markdown of the card for a README
  --json     print the data as the site sends it
  --refresh  ask for a newer map than the one the site has
  --version  print the version

The site gets the name of the account or project you ask about, and nothing
else from your GitHub account. If it has no map yet, it makes one, which takes
a few minutes.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr, newClient(base()))
	if err == nil {
		return
	}
	if ctx.Err() != nil {
		fmt.Fprintln(os.Stderr, "Stopped. A map that was started goes on by itself; ask again later.")
		os.Exit(130)
	}
	fmt.Fprintln(os.Stderr, "gh machcone:", clean(err.Error()))
	os.Exit(1)
}

// base is the site, or a copy of it that somebody runs.
func base() string {
	if u := os.Getenv("MACHCONE_URL"); u != "" {
		return strings.TrimRight(u, "/")
	}
	return site
}

func run(ctx context.Context, args []string, out, progress io.Writer, c *client) error {
	f := flag.NewFlagSet("gh machcone", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	web := f.Bool("web", false, "")
	card := f.Bool("card", false, "")
	raw := f.Bool("json", false, "")
	refresh := f.Bool("refresh", false, "")
	ver := f.Bool("version", false, "")

	// The flag package stops at the first name, but flags may follow it here.
	var names []string
	for rest := args; ; {
		if err := f.Parse(rest); errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(out, usage)
			return nil
		} else if err != nil {
			return fmt.Errorf("%w (see gh machcone --help)", err)
		}
		if f.NArg() == 0 {
			break
		}
		names, rest = append(names, f.Arg(0)), f.Args()[1:]
	}
	if *ver {
		fmt.Fprintln(out, "gh machcone", version)
		return nil
	}
	if len(names) > 1 {
		return errors.New("name one account or project at a time")
	}
	if *web && (*card || *raw || *refresh) || *card && *raw {
		return errors.New("these flags do not go together")
	}

	t, err := pick(ctx, names)
	if err != nil {
		return err
	}
	if *web {
		fmt.Fprintln(out, c.page(t))
		return open(c.page(t))
	}
	body, err := c.read(ctx, t, *refresh, progress)
	if err != nil {
		return err
	}
	switch {
	case *raw:
		_, err = fmt.Fprintln(out, string(body))
	case *card:
		fmt.Fprintln(out, markdown(c.base, t))
	case t.project():
		var p project
		if err = json.Unmarshal(body, &p); err == nil {
			showProject(out, p, c.page(t))
		}
	default:
		var m account
		if err = json.Unmarshal(body, &m); err == nil {
			showAccount(out, m, c.page(t))
		}
	}
	return err
}

// pick turns the argument into an account or a project. Without one it is the account that gh is signed in with.
func pick(ctx context.Context, names []string) (target, error) {
	if len(names) == 0 {
		login, err := gh(ctx, "api", "--hostname", "github.com", "user", "--jq", ".login")
		if err != nil {
			return "", fmt.Errorf("could not tell who you are, so name an account: %w", err)
		}
		return parseTarget(login)
	}
	if names[0] != "." {
		return parseTarget(names[0])
	}
	text, err := gh(ctx, "repo", "view", "--json", "nameWithOwner,isPrivate,url")
	if err != nil {
		return "", fmt.Errorf("no GitHub project found in this folder: %w", err)
	}
	return publicProject(text)
}

// publicProject reads what gh says about this folder. The name of a private project never leaves this computer.
func publicProject(text string) (target, error) {
	var r struct {
		NameWithOwner, URL string
		IsPrivate          *bool
	}
	if err := json.Unmarshal([]byte(text), &r); err != nil {
		return "", err
	}
	if !strings.HasPrefix(r.URL, "https://github.com/") {
		return "", errors.New("the project in this folder is not on github.com")
	}
	if r.IsPrivate == nil || *r.IsPrivate {
		return "", errors.New("the project in this folder is private, and Machcone reads public ones only")
	}
	return parseTarget(r.NameWithOwner)
}

// gh asks the GitHub command line, which keeps the sign-in to itself.
func gh(ctx context.Context, args ...string) (string, error) {
	name := os.Getenv("GH_PATH")
	if name == "" {
		name = "gh"
	}
	out, err := exec.CommandContext(ctx, name, args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return "", errors.New(strings.TrimSpace(string(exit.Stderr)))
	}
	return strings.TrimSpace(string(out)), err
}

func open(url string) error {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	}
	if err := exec.Command(name, args...).Start(); err != nil {
		return errors.New("no browser could be opened; the address is above")
	}
	return nil
}

func day(t time.Time) string { return t.Local().Format("2 January 2006") }
