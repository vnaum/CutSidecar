//go:build !linux

package main

import "fyne.io/fyne/v2"

func startX11Tray(fyne.Window) (func(), bool) { return nil, false }
