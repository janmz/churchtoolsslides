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
- Das Programm gehört nicht in das gemeinsam beschreibbare Verzeichnis.
- Liedfolien mit eingebetteten Objekten oder verknüpften Dateien werden
  abgelehnt. Die Namen der Verfasser der Vorlage werden nicht übernommen.
- An kirchenjahr-evangelisch.de werden keine Gemeinde- oder Personendaten
  übertragen.
