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
- The program does not belong into the directory others can write to.
- Song slides with embedded objects or linked files are refused. The names of
  the template's authors are not copied.
- No congregation or personal data is sent to kirchenjahr-evangelisch.de.
