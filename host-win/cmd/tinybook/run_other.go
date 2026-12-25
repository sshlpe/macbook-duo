//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/sshlpe/macbook-duo/host-win/internal/host"
	"github.com/sshlpe/macbook-duo/host-win/internal/logx"
)

// Fuera de Windows (desarrollo): sin bandeja, log en la terminal, Ctrl+C para salir.
func run(c *host.Controller, pair bool, logPath string) {
	c.OnStatus = func(s host.Status) { logx.Printf("estado: en línea=%v teléfono=%q", s.Online, s.Device) }
	if pair {
		c.StartPairing()
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	c.Stop()
}

func special() bool                 { return false }
func consoleLog() bool              { return true }
func platformName() string          { return runtime.GOOS + " (desarrollo: patrón de prueba, sin input real)" }
func singleInstance(bool) bool      { return true }
func showResult(bool, string)       {}
func makeUpdater() host.HostUpdater { return nil }

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
