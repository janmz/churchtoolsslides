# Security

*Deutsche Fassung: [SECURITY.de.md](SECURITY.de.md)*

Please do not report vulnerabilities in public; use "Report a vulnerability" in
the "Security" tab of the repository.

- The program only reads from ChurchTools and sees what your account may see.
- Credentials are stored encrypted and bound to the PC in the user profile,
  never in the shared working directory.
- The group check (`editor_group`) only guards the use of the program. Access to
  templates and presentations is controlled by the permissions of the directory.
- Presentations contain the name of the person preaching in the next service.
  They are deleted after the configured time, as soon as a new presentation is
  created for the campus; renamed files are kept.
- The web interface (`serve`) listens on `127.0.0.1` only, without encryption,
  because the data does not leave the PC. Access needs the link from the program
  window; each link works once and access ends with the program. Requests of other
  web pages are refused. Do not pass the link on: it allows listing directories of
  this PC and creating presentations.
- The path of the template is part of the shared settings: whoever can write there
  decides which file the program opens for everybody. If it is on another computer
  than the working directory, each person has to confirm that computer once,
  because Windows sends it the login when the file is opened.
- The program never deletes copies in the personal output directory. They contain
  names: please delete old ones yourself and do not use a publicly shared folder.
- The program does not belong into the directory others can write to.
- Song slides with embedded objects or linked files are refused. The names of
  the template's authors are not copied.
- No congregation or personal data is sent to kirchenjahr-evangelisch.de.
