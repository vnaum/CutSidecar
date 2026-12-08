package main

import (
	"context"
	"fmt"

	"fyne.io/fyne/v2"
)

type printJob struct {
	ID       string `xmlrpc:"job.id"`
	Document string `xmlrpc:"job.doc-name"`
	Printer  string `xmlrpc:"job.printer-name"`
	Cost     string `xmlrpc:"job.formatted-cost"`
	Pages    int    `xmlrpc:"job.total-pages"`
}
type popupConfig struct {
	Type     string `xmlrpc:"print.conf.popup-type"`
	Personal bool   `xmlrpc:"print.conf.can-charge-to-personal"`
	List     bool   `xmlrpc:"print.conf.can-charge-to-account-from-list"`
	PIN      bool   `xmlrpc:"print.conf.can-charge-to-account-with-pin"`
	Other    bool   `xmlrpc:"print.conf.can-charge-to-other-user"`
	Rate     bool   `xmlrpc:"print.conf.must-select-charge-rate"`
}

func (c *client) identityCall(ctx context.Context, method string, extra []interface{}, out interface{}) error {
	args, err := identity(c.user)
	if err != nil {
		return err
	}
	return c.call(ctx, method, append(args, extra...), out)
}
func (c *client) pendingJobs(ctx context.Context) ([]printJob, error) {
	var jobs []printJob
	err := c.identityCall(ctx, "client.getPendingPrintJobs", nil, &jobs)
	return jobs, err
}
func (c *client) popup(ctx context.Context, id string) (popupConfig, error) {
	var cfg popupConfig
	err := c.identityCall(ctx, "client.getPrintJobPopupConfig", []interface{}{id}, &cfg)
	return cfg, err
}
func (c *client) updateJob(ctx context.Context, id string, cancel bool) error {
	args := map[string]interface{}{}
	if !cancel {
		args["account-to-charge-type"] = "PersonalAccount"
	}
	var result []interface{}
	if err := c.identityCall(ctx, "client.updatePendingPrintJob", []interface{}{id, cancel, args}, &result); err != nil {
		return err
	}
	if len(result) == 0 {
		return fmt.Errorf("empty print job response")
	}
	ok, valid := result[0].(bool)
	if !valid {
		return fmt.Errorf("invalid print job response")
	}
	if !ok {
		if len(result) > 2 {
			if message, ok := result[2].(string); ok && message != "" {
				return fmt.Errorf("%s", message)
			}
		}
		return fmt.Errorf("server rejected print job update")
	}
	return nil
}

type serverDialog struct {
	Request map[string]interface{}
	Job     map[string]interface{}
}

func (c *client) pendingDialogs(ctx context.Context) ([]serverDialog, error) {
	var raw [][]map[string]interface{}
	if err := c.identityCall(ctx, "client.getClientDialogs", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]serverDialog, 0, len(raw))
	for _, pair := range raw {
		if len(pair) != 2 {
			return nil, fmt.Errorf("invalid server dialog response")
		}
		out = append(out, serverDialog{pair[0], pair[1]})
	}
	return out, nil
}
func (c *client) respondDialog(ctx context.Context, jobID, dialogID string, response map[string]interface{}) error {
	var ignored interface{}
	return c.identityCall(ctx, "client.setClientDialogResponse", []interface{}{jobID, dialogID, response}, &ignored)
}
func stringField(data map[string]interface{}, key string) string {
	v, _ := data[key].(string)
	return v
}
func stringList(data map[string]interface{}, key string) ([]string, error) {
	v, ok := data[key]
	if !ok {
		return nil, nil
	}
	items, ok := v.([]interface{})
	if !ok {
		return nil, fmt.Errorf("invalid %s", key)
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("invalid %s entry", key)
		}
		result = append(result, s)
	}
	return result, nil
}
func (cfg popupConfig) supportsPersonal() bool {
	return cfg.Type == "Confirmation" && cfg.Personal && !cfg.Rate && !cfg.List && !cfg.PIN && !cfg.Other
}

func handlePrintJobs(ctx context.Context, c *client, w fyne.Window) error {
	jobs, err := c.pendingJobs(ctx)
	if err != nil {
		return err
	}
	for _, job := range jobs {
		if job.ID == "" {
			return fmt.Errorf("print job has no ID")
		}
		cfg, err := c.popup(ctx, job.ID)
		if err != nil {
			return err
		}
		if !cfg.supportsPersonal() {
			return fmt.Errorf("print job %q requires unsupported account selection (%s); use the official client", job.Document, cfg.Type)
		}
		print, err := askJob(ctx, w, job)
		if err != nil {
			return err
		}
		if err = c.updateJob(ctx, job.ID, !print); err != nil {
			return fmt.Errorf("print job %q: %w", job.Document, err)
		}
	}
	return nil
}
func handleDialogs(ctx context.Context, c *client, w fyne.Window) error {
	dialogs, err := c.pendingDialogs(ctx)
	if err != nil {
		return err
	}
	for _, d := range dialogs {
		id, jobID := stringField(d.Request, "uniqueID"), stringField(d.Job, "job.id")
		if id == "" || jobID == "" {
			return fmt.Errorf("server dialog is missing identifiers")
		}
		response, err := askServerDialog(ctx, w, d)
		if err != nil {
			return err
		}
		if err = c.respondDialog(ctx, jobID, id, response); err != nil {
			return fmt.Errorf("unable to send dialog response: %w", err)
		}
	}
	return nil
}
