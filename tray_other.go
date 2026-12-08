//go:build !linux && !cli

package main

func trayAvailable() bool { return true }
