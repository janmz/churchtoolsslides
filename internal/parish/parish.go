// Package parish reads birthdays, appointments and absences of a campus from
// ChurchTools. Only what may be shown in public leaves this package: names of
// persons who agreed, and no reasons or comments of absences.
package parish

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/ctapi"
	"github.com/janmz/churchtools-utilities/textnorm"
)

// Birthday is a person's birthday within the requested period.
type Birthday struct {
	Day  time.Time
	Name string
}

// Activity is an appointment or an absence. For whole days Start and End are
// the first and the last day (both at midnight).
type Activity struct {
	Start, End time.Time
	AllDay     bool
	Absence    bool
	Title      string // of an absence: the person
}

// Source reads the data of one campus.
type Source struct {
	Client   *ctapi.Client
	Loc      *time.Location
	CampusID int
	// SingleCampus: church calendars without a campus belong to this one.
	SingleCampus bool
	// BirthdayGroup has the persons who agreed to the publication; "" = the
	// person field PublishField decides.
	BirthdayGroup string
	// WithoutConsent: without BirthdayGroup the field PublishField is not
	// checked; birthdays of all persons of the campus and the pastors count.
	WithoutConsent bool
	// PastorGroup has the pastors whose absences are shown, "" = none.
	PastorGroup string
	// GroupCalendars are shown without checking who can see them.
	GroupCalendars []string
}

// PublishField is the person field with the consent to publish the birthday,
// used when no BirthdayGroup is set.
const PublishField = "Geburtsdatum veröffentlichen"

// ErrNoBirthdayGroup: neither a group nor the person field tells who agreed.
var ErrNoBirthdayGroup = errors.New("es ist keine ChurchTools-Gruppe eingestellt, deren Mitglieder der Veröffentlichung zugestimmt haben, und das Personenfeld „" + PublishField + "“ ist nicht sichtbar")

// day returns midnight of a point in time.
func (s *Source) day(t time.Time) time.Time {
	y, m, d := t.In(s.Loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, s.Loc)
}

// decode reads the items of a ChurchTools list.
func decode[T any](items []json.RawMessage, what string) ([]T, error) {
	result := make([]T, len(items))
	for i, item := range items {
		if err := json.Unmarshal(item, &result[i]); err != nil {
			return nil, fmt.Errorf("%s nicht lesbar: %w", what, err)
		}
	}
	return result, nil
}

// list loads an unpaginated ChurchTools list.
func list[T any](s *Source, path string, query url.Values, what string) ([]T, error) {
	items, err := s.Client.FetchAPIList(path, query)
	if err != nil {
		return nil, fmt.Errorf("%s nicht lesbar: %w", what, err)
	}
	return decode[T](items, what)
}

// pages loads all pages of a ChurchTools list.
func pages[T any](s *Source, path string, query url.Values, what string) ([]T, error) {
	items, err := s.Client.FetchAPIPages(path, query)
	if err != nil {
		return nil, fmt.Errorf("%s nicht lesbar: %w", what, err)
	}
	return decode[T](items, what)
}

// Birthdays lists the birthdays from one day to another (both inclusive) of
// the persons who agreed: with BirthdayGroup the persons of the campus who are
// active members of it; otherwise the persons of the campus and the members
// of PastorGroup whose field PublishField says yes.
func (s *Source) Birthdays(from, to time.Time) ([]Birthday, error) {
	from, to = s.day(from), s.day(to)
	if strings.TrimSpace(s.BirthdayGroup) == "" {
		return s.publishedBirthdays(from, to)
	}
	_, agreed, err := s.activeMembers(s.BirthdayGroup)
	if err != nil {
		return nil, err
	}
	all, err := s.campusBirthdays(from, to)
	if err != nil {
		return nil, err
	}
	var result []Birthday
	for _, b := range all {
		if agreed[b.id] {
			result = append(result, b.Birthday)
		}
	}
	return sortBirthdays(result), nil
}

// personBirthday is a birthday with the person's ID.
type personBirthday struct {
	Birthday
	id int
}

// campusBirthdays lists the birthdays of the living persons of the campus.
func (s *Source) campusBirthdays(from, to time.Time) ([]personBirthday, error) {
	type entry struct {
		Type        string              `json:"type"`
		Anniversary string              `json:"anniversary"`
		Person      *ctapi.DomainObject `json:"person"`
	}
	entries, err := pages[entry](s, "/persons/birthdays", url.Values{
		"start_date":   {from.Format(time.DateOnly)},
		"end_date":     {to.Format(time.DateOnly)},
		"campus_ids[]": {strconv.Itoa(s.CampusID)},
	}, "geburtstage")
	if err != nil {
		return nil, err
	}
	var result []personBirthday
	seen := map[int]bool{}
	for _, b := range entries {
		id := b.Person.ID()
		if id <= 0 || seen[id] || b.Type != "" && b.Type != "birthday" || gone(b.Person) {
			continue
		}
		day, err := time.ParseInLocation(time.DateOnly, b.Anniversary, s.Loc)
		if err != nil {
			return nil, fmt.Errorf("geburtstag ohne lesbares Datum: %w", err)
		}
		name := personName(b.Person)
		if day.Before(from) || day.After(to) || name == "" {
			continue
		}
		seen[id] = true
		result = append(result, personBirthday{Birthday{Day: day, Name: name}, id})
	}
	return result, nil
}

// sortBirthdays orders by day and name.
func sortBirthdays(result []Birthday) []Birthday {
	sort.SliceStable(result, func(i, j int) bool {
		if !result[i].Day.Equal(result[j].Day) {
			return result[i].Day.Before(result[j].Day)
		}
		return textnorm.FoldAlnum(result[i].Name) < textnorm.FoldAlnum(result[j].Name)
	})
	return result
}

// publishedBirthdays lists the birthdays of the persons of the campus and of
// the pastors, whose field PublishField says yes.
func (s *Source) publishedBirthdays(from, to time.Time) ([]Birthday, error) {
	field := consentField{all: s.WithoutConsent}
	if !s.WithoutConsent {
		var err error
		if field, err = s.publishField(); err != nil {
			return nil, err
		}
	}
	candidates, err := s.campusBirthdays(from, to)
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(candidates))
	known := map[int]bool{}
	for _, b := range candidates {
		known[b.id] = true
		if !field.all { // without consent check their fields are not needed
			ids = append(ids, b.id)
		}
	}
	// Pastors preach here even when they belong to another campus.
	if strings.TrimSpace(s.PastorGroup) != "" {
		_, pastors, err := s.activeMembers(s.PastorGroup)
		if err != nil {
			return nil, fmt.Errorf("pfarrer für die Geburtstage: %w", err)
		}
		for id := range pastors {
			if !known[id] {
				ids = append(ids, id)
			}
		}
	}
	persons, err := s.personFields(ids)
	if err != nil {
		return nil, err
	}
	var result []Birthday
	for _, b := range candidates {
		if p, ok := persons[b.id]; field.all || ok && field.yes(p[field.key]) {
			result = append(result, b.Birthday)
		}
	}
	for _, id := range ids {
		p, ok := persons[id]
		if known[id] || !ok || !field.all && !field.yes(p[field.key]) || gonePerson(p) {
			continue
		}
		var birthday, first, last string
		_ = json.Unmarshal(p["birthday"], &birthday)
		_ = json.Unmarshal(p["firstName"], &first)
		_ = json.Unmarshal(p["lastName"], &last)
		name := strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last))
		if day, ok := s.anniversary(birthday, from, to); ok && name != "" {
			result = append(result, Birthday{Day: day, Name: name})
		}
	}
	if len(result) == 0 && len(candidates) > 0 && !field.all {
		return nil, field.explain(candidates, persons)
	}
	return sortBirthdays(result), nil
}

// explain tells why nobody of the persons with a birthday agreed: counts and
// the values found, never names.
func (c consentField) explain(candidates []personBirthday, persons map[int]map[string]json.RawMessage) error {
	read, withField := 0, 0
	values := map[string]bool{}
	for _, b := range candidates {
		p, ok := persons[b.id]
		if !ok {
			continue
		}
		read++
		if value, ok := p[c.key]; ok {
			withField++
			if len(values) < 10 {
				values[string(value)] = true
			}
		}
	}
	switch {
	case read == 0:
		return fmt.Errorf("%d Geburtstage gefunden, aber die Personen sind nicht lesbar", len(candidates))
	case withField == 0:
		return fmt.Errorf("%d Geburtstage gefunden, aber ChurchTools liefert das Feld „%s“ (%s) bei den Personen nicht mit – fehlt das Recht, es zu sehen?", len(candidates), PublishField, c.key)
	}
	list := make([]string, 0, len(values))
	for v := range values {
		list = append(list, v)
	}
	sort.Strings(list)
	options := make([]string, 0, len(c.yesOptions))
	for id := range c.yesOptions {
		options = append(options, id)
	}
	sort.Strings(options)
	return fmt.Errorf("%d Geburtstage gefunden, bei keiner Person steht „%s“ auf Ja (Werte: %s; Ja-Auswahl: %s)",
		len(candidates), PublishField, strings.Join(list, ", "), strings.Join(options, ", "))
}

// anniversary returns the birthday within the days from to to. Born on
// 29 February: 1 March in other years.
func (s *Source) anniversary(birthday string, from, to time.Time) (time.Time, bool) {
	born, err := time.Parse(time.DateOnly, birthday)
	if err != nil {
		return time.Time{}, false
	}
	for year := from.Year(); year <= to.Year(); year++ {
		day := time.Date(year, born.Month(), born.Day(), 0, 0, 0, 0, s.Loc)
		if !day.Before(from) && !day.After(to) {
			return day, true
		}
	}
	return time.Time{}, false
}

// gonePerson reports whether a person read from /persons is archived or has died.
func gonePerson(p map[string]json.RawMessage) bool {
	var archived bool
	var died *string
	_ = json.Unmarshal(p["isArchived"], &archived)
	_ = json.Unmarshal(p["dateOfDeath"], &died)
	return archived || died != nil && *died != ""
}

// consentField is the definition of PublishField.
type consentField struct {
	all        bool // WithoutConsent: everybody counts
	key        string
	yesOptions map[string]bool // IDs of the options named "Ja"
}

// personCategories are the field categories of persons (not of groups).
var personCategories = map[string]bool{"f_address": true, "f_church": true, "f_category": true, "f_datasecurity": true, "f_growpath": true}

// publishField finds PublishField among the database fields.
func (s *Source) publishField() (consentField, error) {
	type field struct {
		Key            string `json:"key"`
		Name           string `json:"name"`
		NameTranslated string `json:"nameTranslated"`
		IsActive       *bool  `json:"isActive"`
		FieldCategory  struct {
			InternCode string `json:"internCode"`
		} `json:"fieldCategory"`
		Options []struct {
			ID   json.RawMessage `json:"id"`
			Name *string         `json:"name"`
		} `json:"options"`
	}
	fields, err := list[field](s, "/dbfields", url.Values{"include[]": {"options"}}, "personenfelder")
	if err != nil {
		return consentField{}, fmt.Errorf("%w (%v)", ErrNoBirthdayGroup, err)
	}
	want := textnorm.FoldAlnum(PublishField)
	for _, f := range fields {
		if f.Key == "" || f.IsActive != nil && !*f.IsActive || !personCategories[f.FieldCategory.InternCode] ||
			textnorm.FoldAlnum(f.Name) != want && textnorm.FoldAlnum(f.NameTranslated) != want {
			continue
		}
		c := consentField{key: f.Key, yesOptions: map[string]bool{}}
		for _, o := range f.Options {
			if o.Name != nil && isYes(*o.Name) {
				c.yesOptions[strings.Trim(string(o.ID), `"`)] = true
			}
		}
		return c, nil
	}
	return consentField{}, ErrNoBirthdayGroup
}

// isYes reports whether a text means consent.
func isYes(text string) bool {
	switch textnorm.FoldAlnum(text) {
	case "ja", "yes", "true", "1", "x":
		return true
	}
	return false
}

// yes reads the value of the field: a checkbox, an option or a text.
func (c consentField) yes(value json.RawMessage) bool {
	var v any
	if json.Unmarshal(value, &v) != nil {
		return false
	}
	switch v := v.(type) {
	case bool:
		return v
	case float64:
		if len(c.yesOptions) > 0 {
			return c.yesOptions[strconv.FormatFloat(v, 'f', -1, 64)]
		}
		return v == 1
	case string:
		if len(c.yesOptions) > 0 {
			return c.yesOptions[v] || isYes(v)
		}
		return isYes(v)
	case []any: // multiple choice
		for _, item := range v {
			if raw, err := json.Marshal(item); err == nil && c.yes(raw) {
				return true
			}
		}
	}
	return false
}

// personFields reads the fields of persons, 50 at a time.
func (s *Source) personFields(ids []int) (map[int]map[string]json.RawMessage, error) {
	result := map[int]map[string]json.RawMessage{}
	for start := 0; start < len(ids); start += 50 {
		chunk := ids[start:min(start+50, len(ids))]
		query := url.Values{"limit": {strconv.Itoa(len(chunk))}}
		for _, id := range chunk {
			query.Add("ids[]", strconv.Itoa(id))
		}
		persons, err := pages[map[string]json.RawMessage](s, "/persons", query, "personen")
		if err != nil {
			return nil, err
		}
		for _, p := range persons {
			var id int
			if json.Unmarshal(p["id"], &id) == nil && id > 0 {
				result[id] = p
			}
		}
	}
	return result, nil
}

// gone reports whether a person is archived or has died.
func gone(p *ctapi.DomainObject) bool {
	archived, _ := p.DomainAttributes["isArchived"].(bool)
	died, _ := p.DomainAttributes["dateOfDeath"].(string)
	return archived || died != ""
}

func personName(p *ctapi.DomainObject) string {
	first, _ := p.DomainAttributes["firstName"].(string)
	last, _ := p.DomainAttributes["lastName"].(string)
	if name := strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last)); name != "" {
		return name
	}
	return strings.TrimSpace(p.Title)
}

// activeMembers returns the persons in a group. Requested, waiting and ended
// memberships do not count.
func (s *Source) activeMembers(groupName string) (groupID int, persons map[int]bool, err error) {
	group, err := s.Client.FindGroupByName(groupName)
	if err != nil {
		return 0, nil, err
	}
	type member struct {
		Person  *ctapi.DomainObject `json:"person"`
		Status  string              `json:"groupMemberStatus"`
		EndDate *string             `json:"memberEndDate"`
	}
	members, err := pages[member](s, fmt.Sprintf("/groups/%d/members", group.ID),
		url.Values{"group_member_statuses[]": {"active"}}, fmt.Sprintf("mitglieder der Gruppe %q", groupName))
	if err != nil {
		return 0, nil, err
	}
	today := time.Now().In(s.Loc).Format(time.DateOnly)
	persons = map[int]bool{}
	for _, m := range members {
		ended := m.EndDate != nil && *m.EndDate != "" && *m.EndDate < today
		if id := m.Person.ID(); id > 0 && m.Status == "active" && !ended {
			persons[id] = true
		}
	}
	return group.ID, persons, nil
}

// Activities lists appointments and absences of pastors that touch the days
// from one to another (both inclusive), sorted by start. Parts that cannot be
// read are reported as notes.
func (s *Source) Activities(from, to time.Time) (result []Activity, notes []string, err error) {
	from, to = s.day(from), s.day(to)
	result, notes, err = s.appointments(from, to)
	if err != nil {
		return nil, notes, err
	}
	if strings.TrimSpace(s.PastorGroup) == "" {
		notes = append(notes, "Abwesenheiten fehlen: Es ist keine ChurchTools-Gruppe der hauptamtlichen Pfarrer eingestellt.")
	} else if absences, err := s.absences(from, to); err != nil {
		notes = append(notes, fmt.Sprintf("Abwesenheiten fehlen: %v", err))
	} else {
		result = append(result, absences...)
	}
	// What began earlier is listed on the first day.
	shown := func(a Activity) time.Time {
		if a.Start.Before(from) {
			return from
		}
		return a.Start
	}
	slices.SortStableFunc(result, func(a, b Activity) int {
		if c := shown(a).Compare(shown(b)); c != 0 {
			return c
		}
		return strings.Compare(a.Title, b.Title)
	})
	// The same appointment may be in several calendars.
	return slices.CompactFunc(result, func(a, b Activity) bool {
		return a.Start.Equal(b.Start) && a.End.Equal(b.End) && a.Absence == b.Absence && a.Title == b.Title
	}), notes, nil
}

// calendar has the type, which ctapi.Calendar does not offer.
type calendar struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	CampusID *int   `json:"campusId"`
	Type     string `json:"type"`
}

// calendars returns the church and group calendars of the campus. Group
// calendars without a campus are included, their visibility decides.
func (s *Source) calendars() (byID map[int]calendar, notes []string, err error) {
	all, err := list[calendar](s, "/calendars", nil, "kalender")
	if err != nil {
		return nil, nil, err
	}
	byID = map[int]calendar{}
	var unassigned []string
	for _, c := range all {
		campus := 0
		if c.CampusID != nil {
			campus = *c.CampusID
		}
		switch {
		case c.Type != "church" && c.Type != "group", campus != s.CampusID && campus != 0:
			// personal calendars and other campuses
		case c.Type == "church" && campus == 0 && !s.SingleCampus:
			unassigned = append(unassigned, c.Name)
		default:
			byID[c.ID] = c
		}
	}
	if len(unassigned) > 0 {
		notes = append(notes, "Ohne Termine aus Kalendern, die in ChurchTools keiner Gemeinde zugeordnet sind: "+strings.Join(unassigned, ", "))
	}
	return byID, notes, nil
}

// appointment is one occurrence in a calendar.
type appointment struct {
	Appointment struct {
		Base struct {
			Title      string   `json:"title"`
			AllDay     bool     `json:"allDay"`
			IsInternal bool     `json:"isInternal"`
			Calendar   calendar `json:"calendar"`
		} `json:"base"`
		Calculated struct {
			StartDate string `json:"startDate"`
			EndDate   string `json:"endDate"`
		} `json:"calculated"`
	} `json:"appointment"`
}

func (s *Source) appointments(from, to time.Time) (result []Activity, notes []string, err error) {
	calendars, notes, err := s.calendars()
	if err != nil {
		return nil, notes, err
	}
	if len(calendars) == 0 {
		return nil, append(notes, "Für diese Gemeinde ist kein Kalender sichtbar."), nil
	}
	query := url.Values{"from": {from.Format(time.DateOnly)}, "to": {to.Format(time.DateOnly)}}
	for id := range calendars {
		query.Add("calendar_ids[]", strconv.Itoa(id))
	}
	appointments, err := list[appointment](s, "/calendars/appointments", query, "termine")
	if err != nil {
		return nil, notes, err
	}
	canceled, err := s.canceled(from, to)
	if err != nil {
		notes = append(notes, fmt.Sprintf("Abgesagte Gottesdienste nicht erkennbar, bitte die Termine prüfen: %v", err))
	}
	released := map[int]bool{}
	internal := 0
	for _, a := range appointments {
		base := a.Appointment.Base
		cal, ok := calendars[base.Calendar.ID]
		if !ok {
			continue
		}
		activity := Activity{Title: strings.TrimSpace(base.Title), AllDay: base.AllDay}
		if activity.Start, err = s.parse(a.Appointment.Calculated.StartDate); err == nil {
			activity.End, err = s.parse(a.Appointment.Calculated.EndDate)
		}
		if err != nil {
			return nil, notes, fmt.Errorf("termin %q ohne lesbares Datum: %w", activity.Title, err)
		}
		if activity.AllDay {
			activity.Start, activity.End = s.day(activity.Start), s.day(activity.End)
		}
		if activity.Title == "" || canceled[eventKey(cal.ID, activity.Start, activity.Title)] || !touches(activity, from, to) {
			continue
		}
		show, checked := released[cal.ID]
		if !checked {
			reason := ""
			if show, reason = s.released(cal); !show {
				notes = append(notes, fmt.Sprintf("Ohne Termine aus dem Gruppenkalender %q: %s.", cal.Name, reason))
			}
			released[cal.ID] = show
		}
		switch {
		case !show:
		case base.IsInternal:
			internal++
		default:
			result = append(result, activity)
		}
	}
	if internal > 0 {
		notes = append(notes, fmt.Sprintf("Als intern gekennzeichnete Termine weggelassen: %d", internal))
	}
	return result, notes, nil
}

// touches reports whether an activity has a part within the days from to to.
func touches(a Activity, from, to time.Time) bool {
	return a.Start.Before(to.AddDate(0, 0, 1)) && !a.End.Before(from)
}

func eventKey(calendarID int, start time.Time, title string) string {
	return fmt.Sprintf("%d %d %s", calendarID, start.Unix(), textnorm.FoldAlnum(title))
}

// canceled returns the canceled services: their appointments stay in the
// calendar without a mark.
func (s *Source) canceled(from, to time.Time) (map[string]bool, error) {
	events, err := s.Client.ListEventsWithServices(from, to, true)
	if err != nil {
		return nil, err
	}
	result := map[string]bool{}
	for _, e := range events {
		if e.IsCanceled {
			result[eventKey(e.Calendar.ID(), e.StartDate, e.Name)] = true
		}
	}
	return result, nil
}

// released reports whether the appointments of a calendar may be shown, and
// the reason if not.
func (s *Source) released(c calendar) (ok bool, reason string) {
	if c.Type == "church" {
		return true, ""
	}
	for _, name := range s.GroupCalendars {
		if key := textnorm.FoldAlnum(name); key != "" && key == textnorm.FoldAlnum(c.Name) {
			return true, ""
		}
	}
	ok, err := s.visibleToMembers(c.ID)
	if err != nil {
		return false, fmt.Sprintf("Es ist nicht prüfbar, ob ihn alle Gemeindemitglieder sehen (%v)", err)
	}
	return ok, "Es ist nicht bestätigt, dass ihn alle Gemeindemitglieder sehen"
}

// visibleToMembers reports whether the members of the campus can see a
// calendar because of their person status. Permissions of single persons or
// groups do not count: the user may not see all members, so it would remain
// unnoticed that some have no access.
func (s *Source) visibleToMembers(calendarID int) (bool, error) {
	statuses, err := s.memberStatuses()
	if err != nil {
		return false, err
	}
	type candidate struct {
		Type   string  `json:"type"`
		Status *string `json:"personStatusName"`
	}
	candidates, err := list[candidate](s, fmt.Sprintf("/calendars/%d/meetingrequest/candidates", calendarID), nil, "berechtigte")
	if err != nil {
		return false, err
	}
	granted := map[string]bool{}
	for _, c := range candidates {
		if c.Type == "personStatus" && c.Status != nil {
			granted[textnorm.FoldAlnum(*c.Status)] = true
		}
	}
	for _, names := range statuses {
		if !granted[names[0]] && !granted[names[1]] {
			return false, nil
		}
	}
	return true, nil
}

// memberStatuses returns the stored and the translated name of each status
// that counts as church member and occurs in the campus.
func (s *Source) memberStatuses() ([][2]string, error) {
	type status struct {
		ID         int    `json:"id"`
		Name       string `json:"name"`
		Translated string `json:"nameTranslated"`
		IsMember   bool   `json:"isMember"`
	}
	statuses, err := list[status](s, "/statuses", nil, "personenstatus")
	if err != nil {
		return nil, err
	}
	var result [][2]string
	for _, st := range statuses {
		if !st.IsMember {
			continue
		}
		// One person is enough to know that the status is in use.
		persons, err := list[struct{}](s, "/persons", url.Values{
			"status_ids[]": {strconv.Itoa(st.ID)}, "campus_ids[]": {strconv.Itoa(s.CampusID)}, "is_archived": {"false"}, "limit": {"1"},
		}, "gemeindemitglieder")
		if err != nil {
			return nil, err
		}
		if len(persons) > 0 {
			result = append(result, [2]string{textnorm.FoldAlnum(st.Name), textnorm.FoldAlnum(st.Translated)})
		}
	}
	if len(result) == 0 {
		return nil, errors.New("keine Gemeindemitglieder sichtbar")
	}
	return result, nil
}

// absences lists the absences of the pastors assigned to the campus.
func (s *Source) absences(from, to time.Time) ([]Activity, error) {
	groupID, members, err := s.activeMembers(s.PastorGroup)
	if err != nil {
		return nil, err
	}
	names := map[int]string{}
	if len(members) > 0 { // an empty list would mean everybody
		ids := make([]int, 0, len(members))
		for id := range members {
			ids = append(ids, id)
		}
		persons, err := s.Client.ListPersons(ctapi.PersonListOptions{IDs: ids, CampusID: s.CampusID})
		if err != nil {
			return nil, err
		}
		for _, p := range persons {
			if p.CampusID == s.CampusID {
				names[p.ID] = strings.TrimSpace(p.FirstName + " " + p.LastName)
			}
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("in der Gruppe %q ist niemand sichtbar, der dieser Gemeinde zugeordnet ist", s.PastorGroup)
	}
	// Reason and comment are deliberately not read.
	type absence struct {
		Person    *ctapi.DomainObject `json:"person"`
		StartDate string              `json:"startDate"`
		StartTime *string             `json:"startTime"`
		EndDate   string              `json:"endDate"`
		EndTime   *string             `json:"endTime"`
	}
	absences, err := list[absence](s, fmt.Sprintf("/groups/%d/absences", groupID), url.Values{
		"from": {from.Format(time.DateOnly)}, "to": {to.AddDate(0, 0, 1).Format(time.DateOnly)},
	}, "abwesenheiten")
	if err != nil {
		return nil, err
	}
	var result []Activity
	for _, a := range absences {
		name := names[a.Person.ID()]
		if name == "" {
			continue
		}
		start, startTimed, err := s.parseWithTime(a.StartDate, a.StartTime)
		if err != nil {
			return nil, fmt.Errorf("abwesenheit ohne lesbaren Beginn: %w", err)
		}
		end, endTimed, err := s.parseWithTime(a.EndDate, a.EndTime)
		if err != nil {
			return nil, fmt.Errorf("abwesenheit ohne lesbares Ende: %w", err)
		}
		activity := Activity{Start: start, End: end, AllDay: !startTimed || !endTimed, Absence: true, Title: name}
		if activity.AllDay {
			activity.Start, activity.End = s.day(start), s.day(end)
		}
		if touches(activity, from, to) {
			result = append(result, activity)
		}
	}
	return result, nil
}

// parse reads a date or a timestamp.
func (s *Source) parse(value string) (time.Time, error) {
	if t, err := time.ParseInLocation(time.DateOnly, value, s.Loc); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, value)
	return t.In(s.Loc), err
}

// parseWithTime combines a date with an optional time, which may be a full
// timestamp or only the time of day.
func (s *Source) parseWithTime(date string, clock *string) (t time.Time, timed bool, err error) {
	if t, err = s.parse(date); err != nil || clock == nil || *clock == "" {
		return t, false, err
	}
	if full, err := time.Parse(time.RFC3339, *clock); err == nil {
		return full.In(s.Loc), true, nil
	}
	for _, layout := range []string{time.TimeOnly, "15:04"} {
		if c, err := time.Parse(layout, *clock); err == nil {
			y, m, d := t.Date()
			return time.Date(y, m, d, c.Hour(), c.Minute(), 0, 0, s.Loc), true, nil
		}
	}
	return t, false, fmt.Errorf("uhrzeit %q", *clock)
}
