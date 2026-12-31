package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/ctapi"
	"github.com/janmz/churchtools-utilities/ctcli"
	"github.com/janmz/churchtools-utilities/ctconfig"
	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/config"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/winpath"
	"github.com/janmz/churchtools-slides/internal/workspace"
)

// account is a logged-in user.
type account struct {
	cfg      config.Config
	client   *ctapi.Client
	loc      *time.Location
	user     ctapi.Person
	campuses []ctapi.Campus
}

// session is a user working on one campus.
type session struct {
	*account
	campus *workspace.Campus
}

// openAccount reads the user and the campuses.
func openAccount(cfg config.Config, client *ctapi.Client) (*account, error) {
	loc, err := cfg.Location()
	if err != nil {
		return nil, err
	}
	user, err := client.WhoAmI()
	if err != nil {
		return nil, err
	}
	campuses, err := client.ListCampuses()
	if err != nil {
		return nil, fmt.Errorf("gemeinden (Standorte) nicht lesbar: %w", err)
	}
	if len(campuses) == 0 {
		return nil, errors.New("in ChurchTools ist keine Gemeinde (Standort) sichtbar")
	}
	return &account{cfg: cfg, client: client, loc: loc, user: user, campuses: campuses}, nil
}

// openSession logs in, determines the campus, opens (or creates) its
// directory and checks the permission. Missing answers are asked for in the
// terminal.
func openSession() (*session, error) {
	cfg, client, err := connect()
	if err != nil {
		return nil, err
	}
	a, err := openAccount(cfg, client)
	if err != nil {
		return nil, err
	}
	chosen, err := selectCampus(a)
	if err != nil {
		return nil, err
	}

	campus, exists, err := workspace.Find(workDir, chosen.ID)
	if err != nil {
		return nil, err
	}
	settings := workspace.DefaultSettings(chosen.ID, chosen.Name)
	if exists {
		settings = campus.Settings
	} else if interactive() {
		group, err := askDefault(fmt.Sprintf("\nNeue Gemeinde %q. Berechtigte ChurchTools-Gruppe (- = keine Prüfung)", textnorm.Printable(chosen.Name)), settings.EditorGroup)
		if err != nil {
			return nil, err
		}
		if settings.EditorGroup = group; group == "-" {
			settings.EditorGroup = ""
		}
	}
	if err := checkPermission(client, a.user.ID, settings.EditorGroup); err != nil {
		return nil, err
	}
	if !exists {
		if campus, err = createCampus(settings); err != nil {
			return nil, err
		}
	}
	s := &session{account: a, campus: campus}
	if host := s.untrustedHost(); host != "" && interactive() {
		ok, err := ctcli.Confirm(fmt.Sprintf("\nDie Vorlage dieser Gemeinde liegt auf dem Rechner %q. Vertraust du ihm (er erhält deine Windows-Anmeldung)? (j/n): ", textnorm.Printable(host)))
		if err != nil {
			return nil, err
		}
		if ok {
			if err := a.trust(host); err != nil {
				return nil, err
			}
		}
	}
	return s, nil
}

// untrustedHost returns the computer of the template when it differs from the
// one with the working directory and the user has not confirmed it yet.
func (s *session) untrustedHost() string { return s.untrustedHostOf(s.campus.TemplatePath()) }

// untrustedHostOf is untrustedHost for another path, such as the song directory.
func (s *session) untrustedHostOf(path string) string {
	host := winpath.Host(path)
	if host == "" || host == winpath.Host(absolute(workDir)) || slices.Contains(s.cfg.TrustedHosts, host) {
		return ""
	}
	return host
}

// trust stores the confirmation of a computer for this user.
func (a *account) trust(host string) error {
	if host == "" || slices.Contains(a.cfg.TrustedHosts, host) {
		return nil
	}
	hosts := append(slices.Clone(a.cfg.TrustedHosts), host)
	if err := ctconfig.SetJSONKey(configPath, config.KeyTrusted, hosts); err != nil {
		return err
	}
	a.cfg.TrustedHosts = hosts
	return nil
}

// knownCampus returns the user's own campus, the one chosen last or the only
// one.
func (a *account) knownCampus() (ctapi.Campus, bool) {
	for _, id := range []int{a.user.CampusID, a.cfg.CampusID} {
		if c, ok := a.campusByID(id); ok {
			return c, true
		}
	}
	return a.campuses[0], len(a.campuses) == 1
}

func (a *account) campusByID(id int) (ctapi.Campus, bool) {
	for _, c := range a.campuses {
		if c.ID == id {
			return c, true
		}
	}
	return ctapi.Campus{}, false
}

// selectCampus uses --campus or the known campus; otherwise it asks.
func selectCampus(a *account) (ctapi.Campus, error) {
	campuses := a.campuses
	named := make([]ctcli.NamedItem, 0, len(campuses))
	names := make([]string, 0, len(campuses))
	for _, c := range campuses {
		named = append(named, ctcli.NamedItem{ID: c.ID, Name: c.Name})
		names = append(names, c.Name)
	}
	if campusFlag != "" {
		id, err := ctcli.ResolveNamedItem(ctcli.LookupKind{Flag: "--campus", Label: "Gemeinde", ListCmd: "setup test"}, named, campusFlag)
		c, _ := a.campusByID(id)
		return c, err
	}
	if c, ok := a.knownCampus(); ok {
		return c, nil
	}
	if !interactive() {
		return ctapi.Campus{}, fmt.Errorf("du bist keiner Gemeinde zugeordnet – bitte mit --campus angeben (möglich: %s)", strings.Join(names, ", "))
	}
	i, err := choose("Du bist keiner Gemeinde zugeordnet. Für welche Gemeinde?", names)
	if err != nil {
		return ctapi.Campus{}, err
	}
	if err := ctconfig.SetJSONKey(configPath, config.KeyCampusID, campuses[i].ID); err != nil {
		fmt.Fprintf(os.Stderr, "Warnung: Auswahl nicht gespeichert: %v\n", err)
	}
	return campuses[i], nil
}

// checkPermission requires membership in the editor group. It guards the use
// of this program; access to the files themselves is controlled by the rights
// on the working directory.
func checkPermission(client *ctapi.Client, personID int, group string) error {
	if strings.TrimSpace(group) == "" {
		return nil
	}
	member, err := client.PersonIsInGroup(personID, group)
	if err != nil {
		return fmt.Errorf("mitgliedschaft in der Gruppe %q nicht prüfbar: %w", group, err)
	}
	if !member {
		return fmt.Errorf("keine Berechtigung: Du bist nicht Mitglied der ChurchTools-Gruppe %q", group)
	}
	return nil
}

// createCampus copies the PowerPoint template into the new campus directory.
func createCampus(settings workspace.Settings) (*workspace.Campus, error) {
	path, err := findTemplate()
	if err != nil {
		return nil, err
	}
	data, _, err := openTemplate(path)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(settings.Template) {
		// Keep the kind of file, so that PowerPoint can open the copy.
		settings.Template = strings.TrimSuffix(settings.Template, filepath.Ext(settings.Template)) + strings.ToLower(filepath.Ext(path))
	}
	campus, err := workspace.Create(workDir, settings, data)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "Gemeinde eingerichtet: %s\n  Vorlage: %s (Kopie von %s)\n  Regeln:  %s\n",
		campus.Dir, campus.TemplatePath(), path, campus.RulesPath())
	return campus, nil
}

// openTemplate reads a template and checks that it has slide layouts.
func openTemplate(path string) ([]byte, *pptx.Package, error) {
	data, err := workspace.ReadTemplateFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("vorlage nicht lesbar: %w", err)
	}
	pkg, err := pptx.Open(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(pkg.Layouts()) == 0 {
		return nil, nil, fmt.Errorf("%s enthält keine Folienlayouts", path)
	}
	return data, pkg, nil
}

// templateFiles lists the template files in the working directory (also in
// assets/).
func templateFiles() []string {
	var found []string
	for _, dir := range []string{workDir, filepath.Join(workDir, "assets")} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue // assets/ is optional
		}
		for _, e := range entries {
			if !e.IsDir() && isTemplateFile(e.Name()) && !strings.HasPrefix(e.Name(), "~$") {
				found = append(found, filepath.Join(dir, e.Name()))
			}
		}
	}
	return found
}

// isTemplateFile reports whether a file name is a PowerPoint template.
func isTemplateFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".potx" || ext == ".potm"
}

// findTemplate takes the template in the working directory and asks when there
// is none or more than one.
func findTemplate() (string, error) {
	found := templateFiles()
	switch {
	case len(found) == 1:
		return found[0], nil
	case !interactive():
		return "", fmt.Errorf("genau eine PowerPoint-Vorlage (.potx/.potm) im Arbeitsverzeichnis erwartet, gefunden: %d", len(found))
	case len(found) > 1:
		i, err := choose("Welche PowerPoint-Vorlage soll die Gemeinde verwenden?", found)
		if err != nil {
			return "", err
		}
		return found[i], nil
	}
	line, err := ctcli.ReadLine("Pfad der PowerPoint-Vorlage (.potx, .potm oder .pptx): ")
	return cleanPath(line), err
}

// cleanPath removes what terminals add when a file is dropped into them
// (quotes, PowerShell's call operator).
func cleanPath(line string) string {
	line = strings.TrimSpace(line)
	line = strings.TrimSpace(strings.TrimPrefix(line, "& "))
	return strings.Trim(line, `"'`)
}
