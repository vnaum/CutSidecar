//go:build cli

package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"time"

	"golang.org/x/term"
)

type terminal struct {
	in       *bufio.Reader
	out      io.Writer
	password func() (string, error)
}

func (t *terminal) line(prompt string) (string, error) {
	fmt.Fprint(t.out, prompt)
	s, err := t.in.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if err == io.EOF && len(s) == 0 {
		return "", io.EOF
	}
	return strings.TrimSpace(s), nil
}
func (t *terminal) secret(prompt string) (string, error) {
	fmt.Fprint(t.out, prompt)
	s, err := t.password()
	fmt.Fprintln(t.out)
	return s, err
}
func (t *terminal) authenticate(ctx context.Context, c *client, cfg *config, path string) error {
	defaultLogin := cfg.Login
	if defaultLogin == "" {
		defaultLogin = cfg.User
	}
	prompt := "LDAP/VPN username"
	if defaultLogin != "" {
		prompt += " [" + defaultLogin + "]"
	}
	username, err := t.line(prompt + ": ")
	if err != nil {
		return err
	}
	if username == "" {
		username = defaultLogin
	}
	if username == "" {
		return errors.New("username is required")
	}
	password, err := t.secret("Password: ")
	if err != nil {
		return err
	}
	if password == "" {
		return errors.New("password is required")
	}
	result, err := c.authenticate(ctx, username, password, 300)
	password = ""
	if err != nil {
		return err
	}
	if !result.Success {
		if result.Error != "" {
			return fmt.Errorf("authentication rejected: %s", result.Error)
		}
		return errors.New("authentication rejected")
	}
	cfg.Login = username
	if err = saveConfig(path, *cfg); err != nil {
		return fmt.Errorf("cannot save login: %w", err)
	}
	fmt.Fprintln(t.out, "Authenticated.")
	return nil
}
func (t *terminal) printJobs(ctx context.Context, c *client) error {
	jobs, err := c.pendingJobs(ctx)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if job.ID == "" {
			return errors.New("print job has no ID")
		}
		cfg, err := c.popup(ctx, job.ID)
		if err != nil {
			return err
		}
		if !cfg.supportsPersonal() {
			return fmt.Errorf("unsupported account selection (%s); use the official client", cfg.Type)
		}
		fmt.Fprintf(t.out, "\nPrint job: %s\nPrinter: %s\nPages: %d\nCost: %s\n", job.Document, job.Printer, job.Pages, job.Cost)
		for {
			answer, err := t.line("Print or cancel this job? [p/c]: ")
			if err != nil {
				return err
			}
			switch strings.ToLower(answer) {
			case "p", "print":
				err = c.updateJob(ctx, job.ID, false)
			case "c", "cancel":
				err = c.updateJob(ctx, job.ID, true)
			default:
				continue
			}
			if err != nil {
				return err
			}
			break
		}
	}
	return nil
}
func (t *terminal) dialogs(ctx context.Context, c *client) error {
	dialogs, err := c.pendingDialogs(ctx)
	if err != nil {
		return err
	}
	for _, d := range dialogs {
		typ, id, job := stringField(d.Request, "type"), stringField(d.Request, "uniqueID"), stringField(d.Job, "job.id")
		if id == "" || job == "" {
			return errors.New("server dialog is missing identifiers")
		}
		if typ != "MessageDialog" && typ != "TextDialog" && typ != "ChoiceDialog" {
			return fmt.Errorf("unsupported server dialog type %q", typ)
		}
		buttons, err := stringList(d.Request, "buttons")
		if err != nil {
			return err
		}
		if len(buttons) == 0 {
			buttons = []string{"OK", "CANCEL"}
		}
		for _, button := range buttons {
			if button != "OK" && button != "CANCEL" && button != "YES" && button != "NO" {
				return fmt.Errorf("unsupported dialog button %q", button)
			}
		}
		fmt.Fprintf(t.out, "\n%s\n%s\n%s\n", stringField(d.Request, "dialogTitle"), stringField(d.Request, "dialogDesc"), stringField(d.Request, "message"))
		response := map[string]interface{}{}
		switch typ {
		case "TextDialog":
			var text string
			masked, _ := d.Request["masked"].(bool)
			if masked {
				text, err = t.secret(stringField(d.Request, "fieldLabel") + ": ")
			} else {
				text, err = t.line(stringField(d.Request, "fieldLabel") + ": ")
			}
			if err != nil {
				return err
			}
			if text == "" {
				text = stringField(d.Request, "defaultText")
			}
			response["text"] = text
		case "ChoiceDialog":
			choices, e := stringList(d.Request, "choices")
			if e != nil {
				return e
			}
			if len(choices) == 0 {
				return errors.New("choice dialog has no choices")
			}
			for i, choice := range choices {
				fmt.Fprintf(t.out, "%d: %s\n", i+1, choice)
			}
			for {
				var index int
				s, e := t.line("Choice number: ")
				if e != nil {
					return e
				}
				if _, e = fmt.Sscanf(s, "%d", &index); e == nil && index > 0 && index <= len(choices) {
					response["choice"] = choices[index-1]
					break
				}
			}
		}
		for {
			selected, e := t.line("Select [" + strings.Join(buttons, "/") + "]: ")
			if e != nil {
				return e
			}
			selected = strings.ToUpper(selected)
			found := false
			for _, b := range buttons {
				if b == selected {
					found = true
					break
				}
			}
			if !found {
				continue
			}
			if selected != "CANCEL" && typ == "TextDialog" && strings.TrimSpace(response["text"].(string)) == "" {
				fmt.Fprintln(t.out, "Enter a value.")
				continue
			}
			response["selected"] = selected
			break
		}
		if err = c.respondDialog(ctx, job, id, response); err != nil {
			return err
		}
	}
	return nil
}
func (t *terminal) events(ctx context.Context, c *client, cfg *config, path string, actions []string) error {
	for _, action := range actions {
		slog.Info("Received server event", "action", action)
		switch action {
		case "AuthenticationRequested":
			if err := t.authenticate(ctx, c, cfg, path); err != nil {
				return err
			}
		case "AuthenticationExpired":
			fmt.Fprintln(t.out, "Authentication expired.")
		case "PrintJobs":
			if err := t.printJobs(ctx, c); err != nil {
				return err
			}
		case "DialogRequest":
			if err := t.dialogs(ctx, c); err != nil {
				return err
			}
		case "UserMessages":
			var msgs []string
			if err := c.identityCall(ctx, "client.getUserMessages", nil, &msgs); err != nil {
				return err
			}
			for _, msg := range msgs {
				fmt.Fprintln(t.out, msg)
			}
		case "BalanceUpdate":
			fmt.Fprintln(t.out, "Balance changed.")
		default:
			return fmt.Errorf("unsupported server event %q", action)
		}
	}
	return nil
}
func runCLI(ctx context.Context, t *terminal, args []string) error {
	flags := flag.NewFlagSet("cutsidecar-cli", flag.ContinueOnError)
	flags.SetOutput(t.out)
	server := flags.String("server", "", "PaperCut HTTPS server origin")
	user := flags.String("user", "", "PaperCut client identity")
	verbose := flags.Bool("v", false, "enable debug logging")
	login := flags.Bool("login", false, "sign in immediately after connecting")
	if err := flags.Parse(args); err != nil {
		return err
	}
	level := slog.LevelInfo
	if *verbose || strings.EqualFold(os.Getenv("CUTSIDECAR_LOG"), "debug") {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
	path, err := configPath()
	if err != nil {
		return err
	}
	cfg, err := loadConfig(path)
	if err != nil {
		return err
	}
	if *server != "" {
		cfg.Server = *server
	}
	if *user != "" {
		cfg.User = *user
	}
	if cfg.Server == "" {
		cfg.Server, err = t.line("PaperCut server (HTTPS URL): ")
		if err != nil {
			return err
		}
	}
	if cfg.User == "" {
		cfg.User, err = t.line("Client identity [Guest-User]: ")
		if err != nil {
			return err
		}
		if cfg.User == "" {
			cfg.User = "Guest-User"
		}
	}
	c, err := newClient(strings.TrimSpace(cfg.Server), strings.TrimSpace(cfg.User))
	if err != nil {
		return err
	}
	cfg.Server = strings.TrimSpace(cfg.Server)
	cfg.User = c.user
	if err = saveConfig(path, cfg); err != nil {
		return err
	}
	fmt.Fprintln(t.out, "Connecting to PaperCut...")
	startupChecked := false
	for ctx.Err() == nil {
		pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = c.ping(pingCtx)
		cancel()
		if err == nil && !startupChecked {
			var needsLogin bool
			needsLogin, err = c.startupAuthentication(ctx)
			if err == nil {
				startupChecked = true
				if needsLogin || *login {
					if err = t.authenticate(ctx, c, &cfg, path); err != nil {
						return err
					}
				}
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			slog.Warn("Connection failed; retrying in 15 seconds")
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(15 * time.Second):
			}
			continue
		}
		fmt.Fprintln(t.out, "Connected; waiting for server events. Press Ctrl-C to exit.")
		for ctx.Err() == nil {
			actions, e := c.poll(ctx)
			if e != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				slog.Warn("Event polling failed; reconnecting")
				break
			}
			if e = t.events(ctx, c, &cfg, path, actions); e != nil {
				return e
			}
			if len(actions) == 0 {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(time.Second):
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(15 * time.Second):
		}
	}
	return ctx.Err()
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var terminalState *term.State
	if term.IsTerminal(int(os.Stdin.Fd())) {
		terminalState, _ = term.GetState(int(os.Stdin.Fd()))
	}
	go func() {
		<-ctx.Done()
		if terminalState != nil {
			_ = term.Restore(int(os.Stdin.Fd()), terminalState)
		}
		_ = os.Stdin.Close()
	}()
	t := &terminal{in: bufio.NewReader(os.Stdin), out: os.Stdout, password: func() (string, error) {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return "", errors.New("password entry requires an interactive terminal")
		}
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		return string(b), err
	}}
	if err := runCLI(ctx, t, os.Args[1:]); err != nil && ctx.Err() == nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "cutsidecar-cli:", err)
		os.Exit(1)
	}
}
