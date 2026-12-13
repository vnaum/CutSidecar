//go:build !cli

package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

func main() {
	server := flag.String("server", "", "PaperCut HTTPS server origin")
	user := flag.String("user", "Guest-User", "PaperCut client identity")
	verbose := flag.Bool("v", false, "enable debug logging (or CUTSIDECAR_LOG=debug)")
	flag.Parse()
	level := slog.LevelInfo
	if *verbose || strings.EqualFold(os.Getenv("CUTSIDECAR_LOG"), "debug") {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
	slog.Info("CutSidecar starting")
	path, configErr := configPath()
	var saved config
	if configErr == nil {
		saved, configErr = loadConfig(path)
	}
	if saved.User == "" {
		saved.User = "Guest-User"
	}
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "server":
			saved.Server = *server
		case "user":
			saved.User = *user
		}
	})
	a := app.NewWithID("org.cutsidecar.client")
	a.SetIcon(appIcon())
	w := a.NewWindow("CutSidecar")
	w.Resize(fyne.NewSize(440, 230))
	serverEntry := widget.NewEntry()
	serverEntry.SetPlaceHolder("https://print.example.com")
	serverEntry.SetText(saved.Server)
	userEntry := widget.NewEntry()
	userEntry.SetText(saved.User)
	status := widget.NewLabel("Disconnected")
	status.Wrapping = fyne.TextWrapWord
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var current *client
	var stop context.CancelFunc
	var connect *widget.Button
	var login *widget.Button
	authOpen := false
	showLogin := func() {}
	showLogin = func() {
		if current == nil || authOpen {
			return
		}
		authOpen = true
		slog.Info("Opening sign-in dialog")
		c := current
		username := widget.NewEntry()
		username.SetText(saved.Login)
		password := widget.NewPasswordEntry()
		ttl := widget.NewSelect([]string{"1 minute", "5 minutes", "15 minutes", "30 minutes", "60 minutes", "This print job"}, nil)
		ttl.SetSelected("5 minutes")
		form := dialog.NewForm("Printer authentication", "Sign in", "Cancel", []*widget.FormItem{widget.NewFormItem("Username", username), widget.NewFormItem("Password", password), widget.NewFormItem("Remember for", ttl)}, func(ok bool) {
			if !ok {
				authOpen = false
				slog.Info("Sign-in cancelled")
				return
			}
			name, secret, selection := strings.TrimSpace(username.Text), password.Text, ttl.Selected
			password.SetText("")
			if name == "" || secret == "" {
				authOpen = false
				dialog.ShowError(fmt.Errorf("username and password are required"), w)
				return
			}
			seconds := map[string]int{"1 minute": 60, "5 minutes": 300, "15 minutes": 900, "30 minutes": 1800, "60 minutes": 3600, "This print job": 0}[selection]
			slog.Info("Sending authentication request")
			go func() {
				result, err := c.authenticate(ctx, name, secret, seconds)
				fyne.Do(func() {
					authOpen = false
					if current != c {
						return
					}
					if err != nil {
						slog.Warn("Authentication request failed")
						dialog.ShowError(err, w)
					} else if !result.Success {
						slog.Info("Authentication rejected")
						msg := result.Error
						if msg == "" {
							msg = "Authentication failed"
						}
						dialog.ShowError(fmt.Errorf("%s", msg), w)
					} else {
						slog.Info("Authentication succeeded")
						saved.Login = name
						if err := saveConfig(path, saved); err != nil {
							dialog.ShowError(fmt.Errorf("cannot save login: %w", err), w)
						}
						status.SetText("Authenticated: " + result.RealName)
						dialog.ShowInformation("CutSidecar", "Authentication successful", w)
					}
				})
			}()
		}, w)
		form.Show()
	}
	login = widget.NewButton("Sign in", func() { showLogin() })
	login.Disable()
	connect = widget.NewButton("Connect", func() {
		if current != nil {
			if stop != nil {
				stop()
			}
			current = nil
			slog.Info("Disconnected")
			status.SetText("Disconnected")
			login.Disable()
			connect.SetText("Connect")
			serverEntry.Enable()
			userEntry.Enable()
			return
		}
		c, err := newClient(strings.TrimSpace(serverEntry.Text), strings.TrimSpace(userEntry.Text))
		if err != nil {
			dialog.ShowError(err, w)
			return
		}
		if c.user == "" {
			dialog.ShowError(fmt.Errorf("client identity is required"), w)
			return
		}
		if configErr != nil {
			dialog.ShowError(fmt.Errorf("cannot load configuration: %w", configErr), w)
			return
		}
		saved.Server, saved.User = strings.TrimSpace(serverEntry.Text), c.user
		if err := saveConfig(path, saved); err != nil {
			dialog.ShowError(fmt.Errorf("cannot save configuration: %w", err), w)
			return
		}
		current = c
		slog.Info("Connecting to PaperCut server")
		pollCtx, stopPoll := context.WithCancel(ctx)
		stop = stopPoll
		serverEntry.Disable()
		userEntry.Disable()
		login.Enable()
		connect.SetText("Disconnect")
		status.SetText("Connecting…")
		go func() {
			connected := false
			startupChecked := false
			for pollCtx.Err() == nil {
				if !connected {
					pingCtx, cancelPing := context.WithTimeout(pollCtx, 10*time.Second)
					err := c.ping(pingCtx)
					cancelPing()
					if pollCtx.Err() != nil {
						return
					}
					if err != nil {
						slog.Warn("Server ping failed; retrying in 15 seconds")
						fyne.Do(func() {
							if current == c {
								status.SetText("Offline: " + err.Error())
							}
						})
						select {
						case <-pollCtx.Done():
							return
						case <-time.After(15 * time.Second):
						}
						continue
					}
					if !startupChecked {
						wantsLogin, err := c.startupAuthentication(pollCtx)
						if pollCtx.Err() != nil {
							return
						}
						if err != nil {
							slog.Warn("Could not load server authentication policy; retrying in 15 seconds")
							fyne.Do(func() {
								if current == c {
									status.SetText("Offline: " + err.Error())
								}
							})
							select {
							case <-pollCtx.Done():
								return
							case <-time.After(15 * time.Second):
							}
							continue
						}
						startupChecked = true
						if wantsLogin {
							slog.Info("Server requires sign-in at startup")
							fyne.Do(func() {
								if current == c {
									w.Show()
									showLogin()
								}
							})
						}
					}
					connected = true
					slog.Info("Connected; waiting for server events")
					fyne.Do(func() {
						if current == c {
							status.SetText("Connected — authentication not verified")
						}
					})
				}
				actions, err := c.poll(pollCtx)
				if pollCtx.Err() != nil {
					return
				}
				if err != nil {
					slog.Warn("Event polling failed; reconnecting in 15 seconds")
					connected = false
					fyne.Do(func() {
						if current == c {
							status.SetText("Offline: " + err.Error())
						}
					})
					select {
					case <-pollCtx.Done():
						return
					case <-time.After(15 * time.Second):
					}
					continue
				}
				for _, action := range actions {
					slog.Info("Received server event", "action", action)
					var actionErr error
					switch action {
					case "AuthenticationRequested":
						fyne.Do(func() {
							if current == c {
								w.Show()
								showLogin()
							}
						})
					case "AuthenticationExpired":
						fyne.Do(func() {
							if current == c {
								status.SetText("Authentication expired")
							}
						})
					case "BalanceUpdate":
						fyne.Do(func() {
							if current == c {
								status.SetText("Connected — balance changed")
							}
						})
					case "PrintJobs":
						actionErr = handlePrintJobs(pollCtx, c, w)
					case "DialogRequest":
						actionErr = handleDialogs(pollCtx, c, w)
					case "UserMessages":
						var messages []string
						actionErr = c.identityCall(pollCtx, "client.getUserMessages", nil, &messages)
						if actionErr == nil {
							for _, message := range messages {
								message := message
								fyne.Do(func() {
									if current == c {
										a.SendNotification(fyne.NewNotification("PaperCut", message))
									}
								})
							}
						}
					default:
						actionErr = fmt.Errorf("unsupported server action: %s", action)
					}
					if actionErr != nil && pollCtx.Err() == nil {
						slog.Warn("Event handling failed; polling stopped", "action", action)
						fyne.Do(func() {
							if current == c {
								status.SetText("Action requires attention: " + actionErr.Error())
								w.Show()
								dialog.ShowError(actionErr, w)
							}
						})
						return
					}
				}

				if len(actions) == 0 {
					select {
					case <-pollCtx.Done():
						return
					case <-time.After(time.Second):
					}
				}
			}
		}()
	})
	w.SetContent(container.NewVBox(widget.NewLabelWithStyle("CutSidecar", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}), widget.NewForm(widget.NewFormItem("Server", serverEntry), widget.NewFormItem("Client identity", userEntry)), container.NewHBox(connect, login, widget.NewButton("Quit", func() { cancel(); a.Quit() })), status))
	if !trayAvailable() {
		stopTray, ok := startX11Tray(w)
		if ok {
			defer stopTray()
			w.SetCloseIntercept(func() { w.Hide() })
		}
	} else if d, ok := a.(desktop.App); ok {
		d.SetSystemTrayMenu(fyne.NewMenu("CutSidecar", fyne.NewMenuItem("Show", func() { w.Show() }), fyne.NewMenuItem("Quit", func() { cancel(); a.Quit() })))
		w.SetCloseIntercept(func() { w.Hide() })
	}
	w.Show()
	if configErr == nil && saved.Server != "" && saved.User != "" {
		slog.Info("Connecting automatically using saved settings")
		fyne.Do(func() { connect.OnTapped() })
	}
	a.Run()
}
