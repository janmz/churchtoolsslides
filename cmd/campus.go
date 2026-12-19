package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/ctapi"
	"github.com/janmz/churchtools-utilities/ctcli"
	"github.com/janmz/churchtools-utilities/ctconfig"
	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/config"
	"github.com/janmz/churchtools-slides/internal/pptx"
	"github.com/janmz/churchtools-slides/internal/workspace"
)

// session is a logged-in user working on one campus.
type session struct {
	client   *ctapi.Client
	campus   *workspace.Campus
	loc      *time.Location
	campuses []ctapi.Campus
}

// openSession logs in, determines the campus, opens (or creates) its
// directory and checks the permission.
func openSession() (*session, error) {
	cfg, client, err := connect()
	if err != nil {
		return nil, err
	}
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
	chosen, err := selectCampus(campuses, user.CampusID, cfg)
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
	if err := checkPermission(client, user.ID, settings.EditorGroup); err != nil {
		return nil, err
	}
	if !exists {
		if campus, err = createCampus(settings); err != nil {
			return nil, err
		}
	}

	return &session{client: client, campus: campus, loc: loc, campuses: campuses}, nil
}

// selectCampus uses --campus, the user's own campus or the one chosen last;
// otherwise it asks.
func selectCampus(campuses []ctapi.Campus, own int, cfg config.Config) (ctapi.Campus, error) {
	if len(campuses) == 0 {
		return ctapi.Campus{}, fmt.Errorf("in ChurchTools ist keine Gemeinde (Standort) sichtbar")
	}
	byID := map[int]ctapi.Campus{}
	named := make([]ctcli.NamedItem, 0, len(campuses))
	names := make([]string, 0, len(campuses))
	for _, c := range campuses {
		byID[c.ID] = c
		named = append(named, ctcli.NamedItem{ID: c.ID, Name: c.Name})
		names = append(names, c.Name)
	}
	if campusFlag != "" {
		id, err := ctcli.ResolveNamedItem(ctcli.LookupKind{Flag: "--campus", Label: "Gemeinde", ListCmd: "setup test"}, named, campusFlag)
		return byID[id], err
	}
	for _, id := range []int{own, cfg.CampusID} {
		if c, ok := byID[id]; ok {
			return c, nil
		}
	}
	if len(campuses) == 1 {
		return campuses[0], nil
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
	data, err := workspace.ReadTemplateFile(path)
	if err != nil {
		return nil, err
	}
	pkg, err := pptx.Open(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(pkg.Layouts()) == 0 {
		return nil, fmt.Errorf("%s enthält keine Folienlayouts", path)
	}
	campus, err := workspace.Create(workDir, settings, data)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "Gemeinde eingerichtet: %s\n  Vorlage: %s (Kopie von %s)\n  Regeln:  %s\n",
		campus.Dir, campus.TemplatePath(), path, campus.RulesPath())
	return campus, nil
}

// findTemplate looks for template files in the working directory (also in
// assets/) and asks when there is none or more than one.
func findTemplate() (string, error) {
	var found []string
	for _, dir := range []string{workDir, filepath.Join(workDir, "assets")} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue // assets/ is optional
		}
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".potx") && !strings.HasPrefix(e.Name(), "~$") {
				found = append(found, filepath.Join(dir, e.Name()))
			}
		}
	}
	switch {
	case len(found) == 1:
		return found[0], nil
	case !interactive():
		return "", fmt.Errorf("genau eine PowerPoint-Vorlage (.potx) im Arbeitsverzeichnis erwartet, gefunden: %d", len(found))
	case len(found) > 1:
		i, err := choose("Welche PowerPoint-Vorlage soll die Gemeinde verwenden?", found)
		if err != nil {
			return "", err
		}
		return found[i], nil
	}
	line, err := ctcli.ReadLine("Pfad der PowerPoint-Vorlage (.potx oder .pptx): ")
	return cleanPath(line), err
}

// cleanPath removes what terminals add when a file is dropped into them
// (quotes, PowerShell's call operator).
func cleanPath(line string) string {
	line = strings.TrimSpace(line)
	line = strings.TrimSpace(strings.TrimPrefix(line, "& "))
	return strings.Trim(line, `"'`)
}
