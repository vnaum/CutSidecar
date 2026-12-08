//go:build !cli

package main

import (
	"context"
	"fmt"
	"fyne.io/fyne/v2"
)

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
