# Security

*Deutsche Fassung: [SECURITY.de.md](SECURITY.de.md)*

Please do not report vulnerabilities in public; use "Report a vulnerability" in
the "Security" tab of the repository.

- The program only reads from ChurchTools and sees what your account may see.
- Credentials are stored encrypted and bound to the PC in the user profile,
  never in the shared working directory.
- The group check (`editor_group`) only guards the use of the program. Access to
  templates and presentations is controlled by the permissions of the directory.
- Birthdays are shown only for active members of the configured consent group or,
  without a group, for persons with "Geburtsdatum veröffentlichen" = yes (with
  `birthdays_without_consent` for all persons of the campus and the pastor group:
  only switch it on when consent was obtained otherwise), always
  without the age. Birthdays from posts of the campus (`news_title`,
  `birthday_post_title`) are added; they are already published there for the
  congregation. Reason and comment of an absence are not evaluated. Whoever can
  change the shared settings decides about groups and released calendars.
- Presentations contain the name of the person preaching in the next service and,
  depending on the rules, birthdays and absences. They are deleted after the configured time, as soon as a new presentation is
  created for the campus; renamed files are kept. A presentation created again
  for the same day keeps the previous one as `… <n>.bak.pptx`.
- The web interface (`serve`) listens on `127.0.0.1` only, without encryption,
  because the data does not leave the PC. Access needs the link from the program
  window; each link works once and access ends with the program. Requests of other
  web pages are refused. Do not pass the link on: it allows listing directories of
  this PC and creating presentations.
- The paths of the template and of the song directory are part of the shared
  settings: whoever can write there decides which files the program opens for
  everybody. If one of them is on another computer
  than the working directory, each person has to confirm that computer once,
  because Windows sends it the login when the file is opened.
- The program never deletes copies in the personal output directory. They contain
  names: please delete old ones yourself and do not use a publicly shared folder.
- The program does not belong into the directory others can write to.
- Macros (VBA project) and ribbon customisations of a `.potm` template are never
  written to the presentation; song slides with macros are refused.
- Song slides with embedded objects or linked files are refused. The names of
  the template's authors are not copied.
- No congregation or personal data is sent to kirchenjahr-evangelisch.de.
- The program does not contact bibleserver.com; the browser opens the passage
  only when the link is clicked.
- ComfyUI gets only the prompt (Bible passage, title of the sermon and, with
  `<bibeltext>`, the pasted text), no personal data. Its address is personal;
  the default is this computer. A ComfyUI elsewhere in the network receives the
  prompt unencrypted unless it uses `https://`.
