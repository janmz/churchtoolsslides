package main

/*
 * Description: churchtools-slides - Gottesdienstfolien aus dem ChurchTools-Ablauf
 *
 * Reads the running plan of the next service of a campus and creates a
 * PowerPoint presentation from a template and a rule file. Can be used in the
 * browser (serve) or in the terminal.
 * Shared code: ../utilities (github.com/janmz/churchtools-utilities).
 *
 * Author: Jan Neuhaus, VAYA Consulting, https://vaya-consulting.de/development
 *
 * Version: 1.2.0.32 (in version.go zu ändern)
 *
 * ChangeLog:
 * 31.12.26	1.2.0	Features: Liest nun Beiträge und Event-Informationen, korrigiert Schreibweisen und Layout, erlaubt Optionen für die Predigtfolie inkl. Bild, ...
 * 20.12.26	1.1.0	Feature: Oberfläche im Browser mit Regel-Editor
 * 19.12.26	1.0.0	Initial release
 * 19.12.26	0.1.1	Security: audit fixes (imported slides, deletion of old presentations, redirects)
 * 18.12.26	0.1.0	Initial version
 *
 * (c)2026 Jan Neuhaus, VAYA Consulting
 */

import (
	"fmt"
	"os"
	"strings"

	"github.com/inconshreveable/mousetrap"
	"github.com/janmz/churchtools-utilities/ctcli"
	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/cmd"
)

func main() {
	if len(os.Args) == 1 && mousetrap.StartedByExplorer() {
		os.Args = append(os.Args, "serve") // double click: web interface
	}
	err := cmd.Execute(fmt.Sprintf("%s (%s)", Version, BuildTime))
	if err != nil {
		fmt.Fprintln(os.Stderr)
		// Errors may quote server text: no control sequences, but keep lines.
		fmt.Fprintln(os.Stderr, printableLines(err.Error()))
	}
	// Started by double click: keep the window open.
	if mousetrap.StartedByExplorer() {
		_, _ = ctcli.ReadLine("\nEingabetaste drücken, um das Fenster zu schließen ")
	}
	if err != nil {
		os.Exit(1)
	}
}

// printableLines cleans each line for terminal output.
func printableLines(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = textnorm.Printable(line)
	}
	return strings.Join(lines, "\n")
}
