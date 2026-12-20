# Sicherheit

*English version: [SECURITY.md](SECURITY.md)*

Sicherheitslücken bitte nicht öffentlich melden, sondern über „Report a
vulnerability“ im Reiter „Security“ des Repositorys.

- Das Programm liest nur aus ChurchTools und sieht, was das eigene Konto sieht.
- Zugangsdaten liegen verschlüsselt und an den PC gebunden im Benutzerprofil,
  nie im gemeinsamen Arbeitsverzeichnis.
- Die Gruppenprüfung (`editor_group`) schützt nur die Nutzung des Programms. Den
  Zugriff auf Vorlagen und Foliensätze regeln die Rechte des Verzeichnisses.
- Foliensätze enthalten den Namen der Person, die im nächsten Gottesdienst
  predigt. Sie werden nach der eingestellten Zeit gelöscht, sobald für die
  Gemeinde ein neuer Foliensatz erstellt wird; umbenannte Dateien bleiben liegen.
- Die Oberfläche (`serve`) lauscht nur auf `127.0.0.1`, ohne Verschlüsselung,
  weil die Daten den PC nicht verlassen. Zugriff gibt nur der Link aus dem
  Programmfenster; jeder Link gilt einmal, der Zugang endet mit dem Programm.
  Anfragen anderer Webseiten werden abgelehnt. Den Link nicht weitergeben: Er
  erlaubt, Ordner dieses PCs anzuzeigen und Foliensätze zu erstellen.
- Der Pfad der Vorlage steht in den gemeinsamen Einstellungen: Wer dort schreiben
  darf, bestimmt, welche Datei das Programm bei allen öffnet. Liegt sie auf einem
  anderen Rechner als das Arbeitsverzeichnis, muss ihm jede Person einmal
  zustimmen, weil Windows ihm beim Öffnen die Anmeldung sendet.
- Kopien im persönlichen Zielordner löscht das Programm nie. Sie enthalten Namen:
  bitte alte selbst löschen und keinen öffentlich geteilten Ordner verwenden.
- Das Programm gehört nicht in das gemeinsam beschreibbare Verzeichnis.
- Liedfolien mit eingebetteten Objekten oder verknüpften Dateien werden
  abgelehnt. Die Namen der Verfasser der Vorlage werden nicht übernommen.
- An kirchenjahr-evangelisch.de werden keine Gemeinde- oder Personendaten
  übertragen.
