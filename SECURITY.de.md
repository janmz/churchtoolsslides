# Sicherheit

*English version: [SECURITY.md](SECURITY.md)*

Sicherheitslücken bitte nicht öffentlich melden, sondern über „Report a
vulnerability“ im Reiter „Security“ des Repositorys.

- Das Programm liest nur aus ChurchTools und sieht, was das eigene Konto sieht.
- Zugangsdaten liegen verschlüsselt und an den PC gebunden im Benutzerprofil,
  nie im gemeinsamen Arbeitsverzeichnis.
- Die Gruppenprüfung (`editor_group`) schützt nur die Nutzung des Programms. Den
  Zugriff auf Vorlagen und Foliensätze regeln die Rechte des Verzeichnisses.
- Geburtstage erscheinen nur von aktiven Mitgliedern der eingestellten
  Zustimmungsgruppe oder, ohne Gruppe, von Personen mit „Geburtsdatum
  veröffentlichen“ = Ja (mit `birthdays_without_consent` von allen Personen der
  Gemeinde und der Pfarrer-Gruppe: nur einschalten, wenn die Zustimmung anders
  eingeholt wurde), immer ohne Alter. Dazu kommen Geburtstage aus Beiträgen des
  Standorts (`news_title`, `birthday_post_title`), die dort schon für die
  Gemeinde veröffentlicht sind. Grund und Bemerkung einer Abwesenheit wertet
  das Programm nicht aus. Wer die gemeinsamen Einstellungen ändern darf, bestimmt
  Gruppen und freigegebene Kalender.
- Foliensätze enthalten den Namen der Person, die im nächsten Gottesdienst
  predigt, je nach Regeln auch Geburtstage und Abwesenheiten. Sie werden nach der eingestellten Zeit gelöscht, sobald für die
  Gemeinde ein neuer Foliensatz erstellt wird; umbenannte Dateien bleiben liegen. Ein für
  denselben Tag neu erstellter Foliensatz behält den vorigen als `… <Nr>.bak.pptx`.
- Die Oberfläche (`serve`) lauscht nur auf `127.0.0.1`, ohne Verschlüsselung,
  weil die Daten den PC nicht verlassen. Zugriff gibt nur der Link aus dem
  Programmfenster; jeder Link gilt einmal, der Zugang endet mit dem Programm.
  Anfragen anderer Webseiten werden abgelehnt. Den Link nicht weitergeben: Er
  erlaubt, Ordner dieses PCs anzuzeigen und Foliensätze zu erstellen.
- Die Pfade der Vorlage und des Liedordners stehen in den gemeinsamen
  Einstellungen: Wer dort schreiben darf, bestimmt, welche Dateien das Programm
  bei allen öffnet. Liegen sie auf einem
  anderen Rechner als das Arbeitsverzeichnis, muss ihm jede Person einmal
  zustimmen, weil Windows ihm beim Öffnen die Anmeldung sendet.
- Kopien im persönlichen Zielordner löscht das Programm nie. Sie enthalten Namen:
  bitte alte selbst löschen und keinen öffentlich geteilten Ordner verwenden.
- Das Programm gehört nicht in das gemeinsam beschreibbare Verzeichnis.
- Makros (VBA-Projekt) und Menüband-Anpassungen einer `.potm`-Vorlage kommen nie
  in den Foliensatz; Liedfolien mit Makros werden abgelehnt.
- Liedfolien mit eingebetteten Objekten oder verknüpften Dateien werden
  abgelehnt. Die Namen der Verfasser der Vorlage werden nicht übernommen.
- An kirchenjahr-evangelisch.de werden keine Gemeinde- oder Personendaten
  übertragen.
- Das Programm ruft bibleserver.com nicht auf; der Browser öffnet die Stelle erst
  beim Klick auf den Link.
- ComfyUI erhält nur den Prompt (Bibelstelle, Titel der Predigt und mit
  `<bibeltext>` den eingefügten Text), keine Personendaten. Die Adresse ist
  persönlich, Standard ist dieser Rechner. Ein ComfyUI an anderer Stelle im Netz
  erhält den Prompt unverschlüsselt, außer mit `https://`.
