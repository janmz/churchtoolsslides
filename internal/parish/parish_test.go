package parish

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/janmz/churchtools-utilities/ctapi"
)

var berlin = func() *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		panic(err)
	}
	return loc
}()

var sunday = time.Date(2026, 12, 20, 10, 30, 0, 0, berlin)

func person(id int, extra string) string {
	return fmt.Sprintf(`"person":{"title":"Person %[1]d","domainIdentifier":"%[1]d","domainAttributes":{"firstName":"Person","lastName":"%[1]d"%[2]s}}`, id, extra)
}

// answers of a small ChurchTools; tests replace single ones.
func answers() map[string]string {
	member := func(id int, status, end string) string {
		return fmt.Sprintf(`{%s,"groupMemberStatus":%q,"memberEndDate":%s}`, person(id, ""), status, end)
	}
	birthday := func(id int, day, extra string) string {
		return fmt.Sprintf(`{"type":"birthday","date":"1980-01-01","anniversary":%q,"age":46,%s}`, day, person(id, extra))
	}
	appointment := func(calendar int, title, start, end, extra string) string {
		return fmt.Sprintf(`{"appointment":{"base":{"title":%q,"calendar":{"id":%d}%s},"calculated":{"startDate":%q,"endDate":%q}}}`, title, calendar, extra, start, end)
	}
	absence := func(id int, start, end, clocks string) string {
		return fmt.Sprintf(`{%s,"startDate":%q,"endDate":%q%s,"comment":"geheim","absenceReason":{"name":"Krankheit"}}`, person(id, ""), start, end, clocks)
	}
	list := func(items ...string) string { return `{"data":[` + strings.Join(items, ",") + `]}` }
	return map[string]string{
		"/groups": list(`{"id":1,"name":"Geburtstag ja"}`, `{"id":2,"name":"Pfarrer"}`),
		"/groups/1/members": list(member(11, "active", "null"), member(12, "requested", "null"), member(13, "active", `"2020-01-01"`),
			member(14, "active", "null"), member(15, "active", "null"), member(16, "active", "null")),
		"/persons/birthdays": list(
			birthday(16, "2026-12-27", ""), birthday(11, "2026-12-20", ""), birthday(12, "2026-12-21", ""), birthday(13, "2026-12-21", ""),
			birthday(14, "2026-12-21", `,"isArchived":true`), birthday(15, "2026-12-28", ""), birthday(17, "2026-12-21", "")),
		"/calendars": list(`{"id":1,"name":"Gemeinde","campusId":1,"type":"church"}`, `{"id":2,"name":"Anderer Ort","campusId":2,"type":"church"}`,
			`{"id":3,"name":"Offene Gruppe","campusId":null,"type":"group"}`, `{"id":4,"name":"Leitungskreis","campusId":1,"type":"group"}`,
			`{"id":5,"name":"Privat","campusId":1,"type":"personal"}`, `{"id":6,"name":"Ohne Ort","campusId":null,"type":"church"}`),
		"/calendars/appointments": list(
			appointment(1, "Krabbeltreff", "2026-12-21T09:00:00Z", "2026-12-21T10:00:00Z", ""),
			appointment(1, "Planung", "2026-12-21T09:00:00Z", "2026-12-21T10:00:00Z", `,"isInternal":true`),
			appointment(1, "Christvesper", "2026-12-24T15:00:00Z", "2026-12-24T16:00:00Z", ""),
			appointment(1, "Freizeit", "2026-12-18", "2026-12-22", `,"allDay":true`),
			appointment(2, "Fremd", "2026-12-21T09:00:00Z", "2026-12-21T10:00:00Z", ""),
			appointment(3, "Hauskreis", "2026-12-22T18:30:00Z", "2026-12-22T20:00:00Z", ""),
			appointment(4, "Sitzung", "2026-12-22T18:30:00Z", "2026-12-22T20:00:00Z", ""),
			appointment(5, "Zahnarzt", "2026-12-22T18:30:00Z", "2026-12-22T20:00:00Z", "")),
		"/events": list(`{"id":9,"name":"Christvesper","startDate":"2026-12-24T15:00:00Z","endDate":"2026-12-24T16:00:00Z","isCanceled":true,"calendar":{"domainIdentifier":"1"}}`),
		"/statuses": list(`{"id":1,"name":"member","nameTranslated":"Mitglied","isMember":true}`, `{"id":2,"name":"honorary","nameTranslated":"Ehrenmitglied","isMember":true}`,
			`{"id":3,"name":"guest","nameTranslated":"Gast","isMember":false}`),
		"/persons?1":                             list(`{"id":11}`),
		"/persons?2":                             list(),
		"/calendars/3/meetingrequest/candidates": list(`{"type":"personStatus","personStatusName":"Mitglied"}`),
		"/calendars/4/meetingrequest/candidates": list(`{"type":"groupMember","groupName":"Leitung","personStatusName":null}`, `{"type":"personStatus","personStatusName":"Gast"}`),
		"/groups/2/members":                      list(member(21, "active", "null"), member(22, "active", "null")),
		"/persons?ids":                           list(`{"id":21,"firstName":"Person","lastName":"21","campusId":1}`, `{"id":22,"firstName":"Person","lastName":"22","campusId":2}`),
		"/groups/2/absences": list(absence(21, "2026-12-23", "2027-01-03", `,"startTime":null,"endTime":null`),
			absence(21, "2026-12-21", "2026-12-21", `,"startTime":"2026-12-21T08:00:00Z","endTime":"12:00:00"`),
			absence(22, "2026-12-21", "2026-12-22", "")),
	}
}

func source(t *testing.T, data map[string]string) *Source {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/api")
		query := r.URL.Query()
		if key == "/persons" {
			if key += "?ids"; !query.Has("ids[]") {
				key = "/persons?" + query.Get("status_ids[]")
			}
			// Only persons by ID may come from other campuses.
			if query.Get("campus_ids[]") != "1" && !query.Has("ids[]") {
				t.Errorf("persons of other campuses requested: %s", r.URL)
			}
		}
		body, ok := data[key]
		if !ok {
			http.Error(w, `{"message":"verboten"}`, http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return &Source{Client: ctapi.NewClient(srv.URL, "token", "", ""), Loc: berlin, CampusID: 1, BirthdayGroup: "Geburtstag ja", PastorGroup: "Pfarrer"}
}

func TestBirthdaysOnlyWithConsent(t *testing.T) {
	s := source(t, answers())
	got, err := s.Birthdays(sunday, sunday.AddDate(0, 0, 7))
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for _, b := range got {
		text += b.Day.Format("02.01. ") + b.Name + "\n"
	}
	// Not shown: 12 only requested, 13 ended, 14 archived, 15 after the
	// period, 17 not in the group.
	if want := "20.12. Person 11\n27.12. Person 16\n"; text != want {
		t.Errorf("got:\n%s", text)
	}

	s.BirthdayGroup = " "
	if _, err := s.Birthdays(sunday, sunday); !errors.Is(err, ErrNoBirthdayGroup) {
		t.Errorf("err = %v", err)
	}
	s.BirthdayGroup = "Geburtstag"
	if got, err := s.Birthdays(sunday, sunday); err == nil {
		t.Errorf("group with similar name used: %v", got)
	}
}

func TestBirthdaysByPersonField(t *testing.T) {
	data := answers()
	field := func(key, name, category, options string) string {
		return fmt.Sprintf(`{"id":1,"key":%q,"name":%q,"nameTranslated":%q,"isActive":true,"fieldCategory":{"internCode":%q},"options":[%s]}`, key, name, name, category, options)
	}
	data["/dbfields"] = `{"data":[` + field("gruppeGeb", "Geburtsdatum veröffentlichen", "f_group", "") + "," +
		field("cmsfeld3", "Geburtsdatum veröffentlichen", "f_datasecurity", `{"id":7,"name":"Ja"},{"id":8,"name":"Nein"}`) + `]}`
	// 11, 13, 16 and pastor 22 (other campus) agreed; 21 is a pastor of the
	// campus, 22 has a birthday on 1 January in the period of a second test.
	data["/persons?ids"] = `{"data":[` + strings.Join([]string{
		`{"id":11,"cmsfeld3":7}`, `{"id":12,"cmsfeld3":7}`, `{"id":13,"cmsfeld3":"7"}`, `{"id":15,"cmsfeld3":7}`,
		`{"id":16,"cmsfeld3":7}`, `{"id":17,"cmsfeld3":8}`,
		`{"id":21,"firstName":"Person","lastName":"21","birthday":"1970-12-24","cmsfeld3":null}`,
		`{"id":22,"firstName":"Person","lastName":"22","birthday":"1972-01-01","campusId":2,"cmsfeld3":7}`,
	}, ",") + `]}`
	s := source(t, data)
	s.BirthdayGroup = ""
	birthdays := func(from, to time.Time) string {
		got, err := s.Birthdays(from, to)
		if err != nil {
			t.Fatal(err)
		}
		text := ""
		for _, b := range got {
			text += b.Day.Format("02.01.06 ") + b.Name + "\n"
		}
		return text
	}
	// 12 and 13 have birthdays and agreed: the group membership does not count
	// any more. 14 archived, 15 after the period, 17 said no.
	if got, want := birthdays(sunday, sunday.AddDate(0, 0, 7)), "20.12.26 Person 11\n21.12.26 Person 12\n21.12.26 Person 13\n27.12.26 Person 16\n"; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := birthdays(sunday.AddDate(0, 0, 9), sunday.AddDate(0, 0, 14)); got != "01.01.27 Person 22\n" {
		t.Errorf("pastor of another campus:\n%s", got)
	}

	for _, tt := range []struct {
		value string
		want  bool
	}{{`true`, true}, {`false`, false}, {`1`, true}, {`0`, false}, {`"Ja"`, true}, {`"nein"`, false}, {`null`, false}, {`[8,7]`, true}} {
		if got := (consentField{}).yes([]byte(tt.value)); got != tt.want && !strings.HasPrefix(tt.value, "[") {
			t.Errorf("checkbox/text %s: %v", tt.value, got)
		}
		if got := (consentField{yesOptions: map[string]bool{"7": true}}).yes([]byte(tt.value)); tt.value == "[8,7]" && !got {
			t.Errorf("options %s: %v", tt.value, got)
		}
	}
	// Without consent check: also 17 (said no) and pastor 21 (field empty).
	s.WithoutConsent = true
	if got, want := birthdays(sunday, sunday.AddDate(0, 0, 7)), "20.12.26 Person 11\n21.12.26 Person 12\n21.12.26 Person 13\n21.12.26 Person 17\n24.12.26 Person 21\n27.12.26 Person 16\n"; got != want {
		t.Errorf("without consent:\n%s\nwant:\n%s", got, want)
	}
	s.WithoutConsent = false

	// Explanations without names when nobody is left.
	persons := data["/persons?ids"]
	data["/persons?ids"] = `{"data":[{"id":11,"cmsfeld3":8},{"id":16}]}`
	if _, err := s.Birthdays(sunday, sunday.AddDate(0, 0, 7)); err == nil || !strings.Contains(err.Error(), "Werte: 8;") || strings.Contains(err.Error(), "Person 1") {
		t.Errorf("no yes: %v", err)
	}
	data["/persons?ids"] = `{"data":[{"id":11},{"id":16}]}`
	if _, err := s.Birthdays(sunday, sunday.AddDate(0, 0, 7)); err == nil || !strings.Contains(err.Error(), "nicht mit") {
		t.Errorf("field missing: %v", err)
	}
	data["/persons?ids"] = persons
	delete(data, "/dbfields")
	if _, err := s.Birthdays(sunday, sunday); !errors.Is(err, ErrNoBirthdayGroup) {
		t.Errorf("without field: %v", err)
	}
}

func activities(t *testing.T, s *Source) (text, notes string) {
	t.Helper()
	got, noteList, err := s.Activities(sunday, sunday.AddDate(0, 0, 6))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, a := range got {
		layout := "02.01. 15:04"
		if a.AllDay {
			layout = "02.01."
		}
		lines = append(lines, fmt.Sprintf("%s - %s %s %t", a.Start.Format(layout), a.End.Format(layout), a.Title, a.Absence))
	}
	return strings.Join(lines, "\n"), strings.Join(noteList, "\n")
}

func TestActivities(t *testing.T) {
	s := source(t, answers())
	got, notes := activities(t, s)
	want := `18.12. - 22.12. Freizeit false
21.12. 09:00 - 21.12. 12:00 Person 21 true
21.12. 10:00 - 21.12. 11:00 Krabbeltreff false
22.12. 19:30 - 22.12. 21:00 Hauskreis false
23.12. - 03.01. Person 21 true`
	if got != want {
		t.Errorf("got:\n%s", got)
	}
	for _, part := range []string{"Leitungskreis", "Ohne Ort", "intern gekennzeichnete Termine weggelassen: 1"} {
		if !strings.Contains(notes, part) {
			t.Errorf("%q missing in:\n%s", part, notes)
		}
	}
	for _, secret := range []string{"Krankheit", "geheim", "Sitzung", "Zahnarzt", "Planung"} {
		if strings.Contains(got+notes, secret) {
			t.Errorf("%q must not be shown", secret)
		}
	}
	s.GroupCalendars = []string{"leitungskreis"}
	if got, _ := activities(t, s); !strings.Contains(got, "Sitzung") {
		t.Errorf("released calendar missing:\n%s", got)
	}
}

// Without access to a part the list stays restricted and says so.
func TestActivitiesWithoutPermissions(t *testing.T) {
	data := answers()
	for _, path := range []string{"/statuses", "/events", "/groups/2/absences"} {
		delete(data, path)
	}
	got, notes := activities(t, source(t, data))
	if strings.Contains(got, "Hauskreis") || !strings.Contains(got, "Krabbeltreff") {
		t.Errorf("got:\n%s", got)
	}
	for _, part := range []string{"Offene Gruppe", "Abgesagte", "Abwesenheiten fehlen"} {
		if !strings.Contains(notes, part) {
			t.Errorf("%q missing in:\n%s", part, notes)
		}
	}

	// A second member status in use without access to the calendar.
	data = answers()
	data["/persons?2"] = `{"data":[{"id":12}]}`
	if got, _ := activities(t, source(t, data)); strings.Contains(got, "Hauskreis") {
		t.Errorf("calendar shown although not all members see it:\n%s", got)
	}
	// Nobody visible: nothing is proven.
	data = answers()
	data["/persons?1"] = `{"data":[]}`
	if got, _ := activities(t, source(t, data)); strings.Contains(got, "Hauskreis") {
		t.Errorf("calendar shown without proof:\n%s", got)
	}
	// An empty group must not become a request for all persons.
	data = answers()
	data["/groups/2/members"] = `{"data":[]}`
	delete(data, "/persons?ids")
	if _, notes := activities(t, source(t, data)); !strings.Contains(notes, "ist niemand sichtbar") {
		t.Errorf("notes:\n%s", notes)
	}
}
