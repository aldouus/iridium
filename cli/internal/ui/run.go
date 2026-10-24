package ui

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"iridium/internal/config"
	"iridium/internal/mail"
)

func applyNoColor() {
	if os.Getenv("NO_COLOR") != "" {
		lipgloss.SetColorProfile(termenv.Ascii)
	}
}

func Run(cfg config.Config) error {
	applyNoColor()
	th, err := cfg.ResolveTheme()
	if err != nil {
		return err
	}
	var store mail.Store
	signed := false
	if cfg.Demo {
		store = mail.Demo()
		signed = true
	} else if tok, ok := mail.LoadToken(); ok && time.Now().Before(tok.Expiry.Add(time.Hour)) {
		store = mail.NewGmail(tok.AccessToken)
		signed = true
	}
	return runProgram(New(cfg, th, store, signed))
}

func runProgram(m Model) (err error) {
	// Bubble Tea also listens for SIGTERM/SIGINT and sends Quit on the program
	// channel. A second send blocks shutdown and leaves the alt screen up, so
	// this process handles those signals itself.
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithoutSignalHandler())

	defer func() {
		if r := recover(); r != nil {
			_ = p.ReleaseTerminal()
			fmt.Fprintf(os.Stderr, "iridium: panic: %v\n%s\n", r, debug.Stack())
			fmt.Fprintln(os.Stderr, "iridium: terminal restored")
			err = fmt.Errorf("panic: %v", r)
		}
	}()

	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sigs)

	var got os.Signal
	go func() {
		s, ok := <-sigs
		if !ok {
			return
		}
		got = s
		p.Quit()
	}()

	final, runErr := p.Run()
	if fm, ok := final.(Model); ok {
		fm.flushDraftOnExit()
	}
	if got != nil {
		fmt.Fprintf(os.Stderr, "iridium: received %s (terminal restored)\n", got)
	}
	if runErr != nil {
		if errors.Is(runErr, tea.ErrProgramPanic) {
			fmt.Fprintln(os.Stderr, "iridium: panic (terminal restored)")
		}
		if errors.Is(runErr, tea.ErrInterrupted) && got == nil {
			fmt.Fprintln(os.Stderr, "iridium: interrupted (terminal restored)")
		}
		return runErr
	}
	return nil
}
