package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/kolo/xmlrpc"
)

type client struct {
	endpoint, user string
	http           *http.Client
}

func newClient(server, user string) (*client, error) {
	u, err := url.Parse(server)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("server must be an HTTPS origin, for example https://print.example.com")
	}
	u.Path = "/rpc/clients/xmlrpc"
	return &client{endpoint: u.String(), user: user, http: &http.Client{Timeout: 105 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func identity(user string) ([]interface{}, error) {
	host, err := os.Hostname()
	if err != nil {
		return nil, err
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	ips := map[string]bool{}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addresses {
			ip, _, err := net.ParseCIDR(a.String())
			if err == nil && !ip.IsLoopback() && !ip.IsUnspecified() {
				ips[ip.String()] = true
			}
		}
	}
	list := make([]string, 0, len(ips))
	for ip := range ips {
		list = append(list, ip)
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := net.ParseIP(list[i]), net.ParseIP(list[j])
		if (a.To4() != nil) != (b.To4() != nil) {
			return a.To4() != nil
		}
		return list[i] < list[j]
	})
	return []interface{}{user, host, strings.Join(list, ",")}, nil
}

func (c *client) call(ctx context.Context, method string, args []interface{}, out interface{}) (err error) {
	start := time.Now()
	slog.Debug("XML-RPC request started", "method", method)
	defer func() {
		slog.Debug("XML-RPC request finished", "method", method, "duration", time.Since(start), "success", err == nil)
	}()
	req, err := xmlrpc.NewRequest(c.endpoint, method, args)
	if err != nil {
		return err
	}
	req = req.WithContext(ctx)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20+1))
	if err != nil {
		return err
	}
	if len(data) > 4<<20 {
		return fmt.Errorf("server response too large")
	}
	result := xmlrpc.Response(data)
	if err := result.Err(); err != nil {
		return err
	}
	if err := result.Unmarshal(out); err != nil {
		return fmt.Errorf("invalid XML-RPC response: %w", err)
	}
	return nil
}
func (c *client) poll(ctx context.Context) ([]string, error) {
	args, err := identity(c.user)
	if err != nil {
		return nil, err
	}
	args = append(args, 90, 1)
	var actions []string
	err = c.call(ctx, "client.getPendingActions", args, &actions)
	return actions, err
}

type authResult struct {
	Success  bool   `xmlrpc:"success"`
	Error    string `xmlrpc:"error-msg"`
	RealName string `xmlrpc:"realname"`
}

func (c *client) authenticate(ctx context.Context, username, password string, ttl int) (authResult, error) {
	var result authResult
	args, err := identity(c.user)
	if err != nil {
		return result, err
	}
	args = append(args, username, password, ttl)
	err = c.call(ctx, "client.authenticateUser", args, &result)
	return result, err
}

func (c *client) ping(ctx context.Context) error {
	var ok bool
	if err := c.call(ctx, "client.ping", nil, &ok); err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("server rejected ping")
	}
	return nil
}

func (c *client) startupAuthentication(ctx context.Context) (bool, error) {
	args, err := identity(c.user)
	if err != nil {
		return false, err
	}
	var global struct {
		Prompt bool `xmlrpc:"auth-popup-on-startup"`
	}
	if err = c.call(ctx, "client.getGlobalConfig", args[1:], &global); err != nil {
		return false, err
	}
	var user struct {
		Unauthenticated bool `xmlrpc:"conf.unauthenticated-user"`
	}
	if err = c.call(ctx, "client.getUserConfig", args, &user); err != nil {
		return false, err
	}
	slog.Info("Startup authentication policy", "startup_prompt", global.Prompt, "unauthenticated_user", user.Unauthenticated)
	return global.Prompt && user.Unauthenticated, nil
}
