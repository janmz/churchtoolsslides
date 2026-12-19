package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/janmz/churchtools-utilities/ctapi"
	"github.com/janmz/churchtools-utilities/ctcli"
	"github.com/janmz/churchtools-utilities/ctconfig"
	"github.com/janmz/churchtools-utilities/textnorm"
	"github.com/spf13/cobra"

	"github.com/janmz/churchtools-slides/internal/config"
)

var setupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Persönliche Anmeldung anlegen oder prüfen",
	Args:  ctcli.NoSubcommandArgs,
	RunE:  ctcli.SubcommandRequired,
}

var setupInitCmd = &cobra.Command{
	Use:   "init",
	Short: "Instanz und Anmeldung interaktiv einrichten",
	Args:  ctcli.NoSubcommandArgs,
	RunE:  func(*cobra.Command, []string) error { return runSetupInit() },
}

var setupTestCmd = &cobra.Command{
	Use:   "test",
	Short: "Anmeldung und Lesezugriff prüfen",
	Args:  ctcli.NoSubcommandArgs,
	RunE:  runSetupTest,
}

func runSetupInit() error {
	// Load only the file: values from CT_* must never be written to disk.
	var cfg config.Config
	if config.Exists(configPath) {
		var err error
		if cfg, err = config.LoadFile(configPath); err != nil {
			return err
		}
	}
	instance, err := askDefault("ChurchTools-Instanz (Name oder URL)", cfg.BaseURL)
	if err != nil {
		return err
	}
	cfg.BaseURL = ctconfig.NormalizeBaseURL(instance)
	if err := ctconfig.ValidateInstanceURL("base_url", cfg.BaseURL); err != nil {
		return err
	}

	// A sub-instance names its central instance itself (OAuth); offer it, but
	// never use a host derived from the name.
	suggestion := cfg.MainURL
	if suggestion == "" {
		if discovered, err := ctapi.DiscoverMainInstanceURL(cfg.BaseURL); err == nil {
			suggestion = discovered
		}
	}
	mainURL, err := askDefault("Zentralinstanz für die Anmeldung (leer = keine, - = entfernen)", suggestion)
	if err != nil {
		return err
	}
	if cfg.MainURL = ""; mainURL != "" && mainURL != "-" {
		cfg.MainURL = ctconfig.NormalizeBaseURL(mainURL)
	}

	method, err := askDefault("Anmeldung: (t)oken oder (p)asswort", "t")
	if err != nil {
		return err
	}
	if strings.HasPrefix(strings.ToLower(method), "p") {
		user, err := askDefault("Benutzername / E-Mail", cfg.Username)
		if err != nil {
			return err
		}
		password, err := ctcli.ReadPassword("Passwort: ")
		if err != nil {
			return err
		}
		cfg.UsePassword(user, password)
	} else {
		token, err := ctcli.ReadPassword("Login-Token (ChurchTools: Profil → Sicherheit → Login-Token): ")
		if err != nil {
			return err
		}
		cfg.UseLoginToken(token)
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if _, err := login(cfg); err != nil {
		return err
	}
	if err := config.Save(configPath, cfg); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Anmeldung gespeichert (Zugangsdaten verschlüsselt): %s\n", configPath)
	return nil
}

func runSetupTest(cmd *cobra.Command, _ []string) error {
	_, client, err := connect()
	if err != nil {
		return err
	}
	user, err := client.WhoAmI()
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Verbindung OK: %s als %s %s\n", client.BaseURL(), textnorm.Printable(user.FirstName), textnorm.Printable(user.LastName))
	campuses, err := client.ListCampuses()
	if err != nil {
		return fmt.Errorf("gemeinden (Standorte) nicht lesbar: %w", err)
	}
	for _, c := range campuses {
		mark := ""
		if c.ID == user.CampusID {
			mark = "  (eigene Gemeinde)"
		}
		fmt.Fprintf(out, "  %d  %s%s\n", c.ID, textnorm.Printable(c.Name), mark)
	}
	return nil
}
