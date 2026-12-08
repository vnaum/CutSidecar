//go:build !cli

package main

import (
	"context"
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

func jobSummary(job printJob) string {
	return fmt.Sprintf("Document: %s\nPrinter: %s\nPages: %d\nCost: %s", job.Document, job.Printer, job.Pages, job.Cost)
}

func askJob(ctx context.Context, w fyne.Window, job printJob) (bool, error) {
	answer := make(chan bool, 1)
	fyne.Do(func() {
		if ctx.Err() != nil {
			return
		}
		w.Show()
		dialog.ShowCustomConfirm("Confirm print job", "Print", "Cancel job", widget.NewLabel(jobSummary(job)), func(ok bool) { answer <- ok }, w)
	})
	select {
	case result := <-answer:
		return result, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

func askServerDialog(ctx context.Context, w fyne.Window, d serverDialog) (map[string]interface{}, error) {
	typ := stringField(d.Request, "type")
	if typ != "MessageDialog" && typ != "TextDialog" && typ != "ChoiceDialog" {
		return nil, fmt.Errorf("unsupported server dialog type %q", typ)
	}
	buttons, err := stringList(d.Request, "buttons")
	if err != nil {
		return nil, err
	}
	if len(buttons) == 0 {
		buttons = []string{"OK", "CANCEL"}
	}
	for _, button := range buttons {
		if button != "OK" && button != "CANCEL" && button != "YES" && button != "NO" {
			return nil, fmt.Errorf("unsupported dialog button %q", button)
		}
	}
	choices, err := stringList(d.Request, "choices")
	if err != nil {
		return nil, err
	}
	if typ == "ChoiceDialog" && len(choices) == 0 {
		return nil, fmt.Errorf("choice dialog has no choices")
	}
	result := make(chan map[string]interface{}, 1)
	fyne.Do(func() {
		if ctx.Err() != nil {
			return
		}
		w.Show()
		title := stringField(d.Request, "dialogTitle")
		if title == "" {
			title = "PaperCut"
		}
		content := container.NewVBox()
		desc := stringField(d.Request, "dialogDesc")
		if desc != "" {
			label := widget.NewLabel(desc)
			label.Wrapping = fyne.TextWrapWord
			content.Add(label)
		}
		msg := widget.NewLabel(stringField(d.Request, "message"))
		msg.Wrapping = fyne.TextWrapWord
		content.Add(msg)
		if hide, _ := d.Request["hideJobDetails"].(bool); !hide {
			if doc := stringField(d.Job, "job.doc-name"); doc != "" {
				content.Add(widget.NewLabel("Document: " + doc))
			}
		}
		var text *widget.Entry
		var choice *widget.Select
		if typ == "TextDialog" {
			masked, _ := d.Request["masked"].(bool)
			if masked {
				text = widget.NewPasswordEntry()
			} else {
				text = widget.NewEntry()
			}
			text.SetText(stringField(d.Request, "defaultText"))
			content.Add(widget.NewForm(widget.NewFormItem(stringField(d.Request, "fieldLabel"), text)))
		}
		if typ == "ChoiceDialog" {
			choice = widget.NewSelect(choices, nil)
			selected := stringField(d.Request, "defaultChoice")
			for _, item := range choices {
				if item == selected {
					choice.SetSelected(selected)
					break
				}
			}
			content.Add(widget.NewForm(widget.NewFormItem(stringField(d.Request, "fieldLabel"), choice)))
		}
		var box dialog.Dialog
		bar := container.NewHBox()
		for _, name := range buttons {
			name := name
			bar.Add(widget.NewButton(strings.Title(strings.ToLower(name)), func() {
				if name != "CANCEL" && text != nil && strings.TrimSpace(text.Text) == "" {
					dialog.ShowInformation("PaperCut", "Enter a value", w)
					return
				}
				if name != "CANCEL" && choice != nil && choice.Selected == "" {
					dialog.ShowInformation("PaperCut", "Select an item", w)
					return
				}
				response := map[string]interface{}{"selected": name}
				if text != nil {
					response["text"] = text.Text
					text.SetText("")
				}
				if choice != nil {
					response["choice"] = choice.Selected
				}
				box.Hide()
				result <- response
			}))
		}
		content.Add(bar)
		box = dialog.NewCustomWithoutButtons(title, content, w)
		box.Show()
	})
	select {
	case response := <-result:
		return response, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
