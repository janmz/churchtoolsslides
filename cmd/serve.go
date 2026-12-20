package cmd

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/janmz/churchtools-utilities/ctcli"
	"github.com/spf13/cobra"

	"github.com/janmz/churchtools-slides/internal/config"
)

var (
	portFlag      int
	noBrowserFlag bool
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Oberfläche im Browser starten (nur auf diesem PC erreichbar)",
	Args:  ctcli.NoSubcommandArgs,
	RunE:  runServe,
}

func addServeFlags(cmd *cobra.Command) {
	cmd.Flags().IntVarP(&portFlag, "port", "p", 0, fmt.Sprintf("Port der Oberfläche (Standard: gespeicherter Port, sonst %d)", config.DefaultPort))
	cmd.Flags().BoolVar(&noBrowserFlag, "no-browser", false, "Browser nicht öffnen, nur den Link anzeigen")
}

// servePort returns the port from --port, the personal settings or the default.
func servePort() (int, error) {
	port := portFlag
	if port == 0 && config.Exists(configPath) {
		cfg, err := config.LoadFile(configPath)
		if err != nil {
			return 0, err
		}
		port = cfg.Port
	}
	if port == 0 {
		port = config.DefaultPort
	}
	return port, config.ValidatePort(port)
}

func runServe(cmd *cobra.Command, _ []string) error {
	port, err := servePort()
	if err != nil {
		return err
	}
	server := newWebApp(cmd.Root().Version).server(port)
	server.NewLink = func(url string) {
		fmt.Fprintf(cmd.OutOrStdout(), "\nDer Link wurde benutzt. Für einen weiteren Browser: %s\n", url)
	}
	listener, err := server.Listen()
	if err != nil {
		return fmt.Errorf("port %d ist nicht frei – läuft das Programm schon? Anderer Port: churchtools-slides serve --port %d\n(%w)", port, port+1, err)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Oberfläche: %s\n\nDieses Fenster offen lassen, solange die Oberfläche gebraucht wird. Beenden mit Strg+C.\n", server.URL())
	if !noBrowserFlag {
		if err := openBrowser(server.URL()); err != nil {
			fmt.Fprintf(os.Stderr, "Browser nicht geöffnet (%v) – bitte den Link oben öffnen.\n", err)
		}
	}

	web := server.HTTPServer()
	done := make(chan error, 1)
	go func() { done <- web.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctcli.Context().Done():
	}
	// Let a running request finish, so no presentation is cut off.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := web.Shutdown(ctx); err != nil {
		return err
	}
	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func openBrowser(url string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		c = exec.Command("open", url)
	default:
		c = exec.Command("xdg-open", url)
	}
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}
