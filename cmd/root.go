// Package cmd contains the Cobra commands of churchtools-slides. User facing
// text is German; prompts go to stderr.
package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/janmz/churchtools-utilities/ctapi"
	"github.com/janmz/churchtools-utilities/ctcli"
	"github.com/janmz/churchtools-utilities/textnorm"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/janmz/churchtools-slides/internal/config"
)

var (
	configPath string
	workDir    string
	campusFlag string
)

var rootCmd = &cobra.Command{
	Use:   "churchtools-slides",
	Short: "Folien für den nächsten Gottesdienst aus dem ChurchTools-Ablauf erstellen",
	Long: `Erstellt aus dem Ablauf des nächsten Gottesdienstes einer Gemeinde einen
PowerPoint-Foliensatz. Vorlage, Regeln und fertige Foliensätze liegen im
aktuellen Verzeichnis (Ordner "gemeinden"), das mehrere Personen gemeinsam
nutzen können.

Ohne Befehl startet das Programm mit 'create', bei Doppelklick mit der
Oberfläche im Browser ('serve'). Beim ersten Start wird die
Anmeldung an ChurchTools eingerichtet.`,
	Version: "undefined",
	Args:    ctcli.NoSubcommandArgs,
	RunE:    func(cmd *cobra.Command, _ []string) error { return runCreate(cmd) },
}

var app = &ctcli.App{Root: rootCmd}

// Execute runs the root command.
func Execute(versionString string) error {
	// Allow the start by double click in Windows Explorer (see main.go).
	cobra.MousetrapHelpText = ""
	rootCmd.Version = versionString
	app.Configure()
	stop := ctcli.InstallInterruptHandler("Abbruch angefordert (erneut Strg+C beendet sofort).")
	defer stop()
	return app.Finalize(rootCmd.Execute())
}

func init() {
	flags := rootCmd.PersistentFlags()
	flags.StringVarP(&configPath, "config", "c", config.DefaultPath(), "Datei mit der persönlichen Anmeldung")
	flags.StringVarP(&workDir, "dir", "d", ".", "Gemeinsames Arbeitsverzeichnis")
	flags.StringVarP(&campusFlag, "campus", "g", "", "Gemeinde (Name oder ID), sonst die eigene")
	addCreateFlags(rootCmd)
	addCreateFlags(createCmd)
	setupCmd.AddCommand(setupInitCmd, setupTestCmd)
	addServeFlags(serveCmd)
	rootCmd.AddCommand(serveCmd, createCmd, layoutsCmd, decksCmd, setupCmd)
}

// interactive reports whether questions can be asked. NUL is a character
// device too, therefore the check asks for a real terminal.
func interactive() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

// askDefault asks for a value; an empty answer keeps current.
func askDefault(prompt, current string) (string, error) {
	shown := ""
	if current != "" {
		shown = " [" + current + "]"
	}
	line, err := ctcli.ReadLine(prompt + shown + ": ")
	if err != nil {
		return "", err
	}
	if line = strings.TrimSpace(line); line != "" {
		return line, nil
	}
	return current, nil
}

// choose shows a numbered list and returns the chosen index.
func choose(title string, options []string) (int, error) {
	fmt.Fprintf(os.Stderr, "\n%s\n", title)
	for i, o := range options {
		fmt.Fprintf(os.Stderr, "  %d) %s\n", i+1, textnorm.Printable(o))
	}
	for {
		line, err := ctcli.ReadLine(fmt.Sprintf("Nummer (1-%d): ", len(options)))
		if err != nil {
			return 0, err
		}
		if n, err := strconv.Atoi(strings.TrimSpace(line)); err == nil && n >= 1 && n <= len(options) {
			return n - 1, nil
		}
	}
}

// connect loads the personal login (and sets it up on the first start) and
// logs in. The tool only reads from ChurchTools.
func connect() (config.Config, *ctapi.Client, error) {
	if !config.Exists(configPath) {
		if !interactive() {
			return config.Config{}, nil, fmt.Errorf("anmeldung %s fehlt – zuerst 'churchtools-slides setup init' ausführen", configPath)
		}
		fmt.Fprintln(os.Stderr, "Erster Start: Anmeldung an ChurchTools einrichten.")
		if err := runSetupInit(); err != nil {
			return config.Config{}, nil, err
		}
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return cfg, nil, err
	}
	client, err := login(cfg)
	return cfg, client, err
}

func login(cfg config.Config) (*ctapi.Client, error) {
	client := ctapi.NewClient(cfg.BaseURL, cfg.LoginTokenPassword, cfg.Username, cfg.Password)
	client.SetMainInstanceURL(cfg.MainURL)
	if err := client.Login(); err != nil {
		return nil, fmt.Errorf("anmeldung an ChurchTools fehlgeschlagen: %w", err)
	}
	if note := client.LoginRedirectNote(); note != "" {
		fmt.Fprintln(os.Stderr, note)
	}
	return client, nil
}
