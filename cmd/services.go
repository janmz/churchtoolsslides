package cmd

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/janmz/churchtools-utilities/ctapi"
	"github.com/janmz/churchtools-utilities/textnorm"

	"github.com/janmz/churchtools-slides/internal/deck"
)

// searchDays is how far ahead services are searched.
const searchDays = 90

// campusServices lists the services of the session's campus from a point in
// time on, sorted by start.
func (s *session) campusServices(from time.Time) ([]ctapi.Event, error) {
	// ChurchTools evaluates dates in its own time zone: one day more, then
	// filter exactly.
	events, err := s.client.ListEventsWithServices(from.AddDate(0, 0, -1), from.AddDate(0, 0, searchDays), false)
	if err != nil {
		return nil, fmt.Errorf("termine nicht lesbar: %w", err)
	}
	calendars, err := s.client.ListCalendars()
	if err != nil {
		return nil, fmt.Errorf("kalender nicht lesbar: %w", err)
	}
	inCampus := campusFilter(calendars, s.campuses, s.campus.Settings.CampusID)
	var services []ctapi.Event
	for _, e := range events {
		if e.EndDate.After(from) && inCampus(e) && isService(e.Name, s.campus.Settings.ServiceNames) {
			services = append(services, e)
		}
	}
	sort.SliceStable(services, func(i, j int) bool { return services[i].StartDate.Before(services[j].StartDate) })
	return services, nil
}

// campusFilter decides by the calendar whether an event belongs to a campus.
// When the calendar is not visible, the campus name sent with it is used.
func campusFilter(calendars []ctapi.Calendar, campuses []ctapi.Campus, campusID int) func(ctapi.Event) bool {
	byCalendar := map[int]int{}
	for _, c := range calendars {
		id := 0
		if c.CampusID != nil {
			id = *c.CampusID
		}
		byCalendar[c.ID] = id
	}
	name := ""
	for _, c := range campuses {
		if c.ID == campusID {
			name = textnorm.FoldAlnum(c.Name)
		}
	}
	return func(e ctapi.Event) bool {
		if id, ok := byCalendar[e.Calendar.ID()]; ok {
			// With a single campus, calendars often have none assigned.
			return id == campusID || (id == 0 && len(campuses) == 1)
		}
		if e.Calendar != nil {
			if attr, ok := e.Calendar.DomainAttributes["campusName"].(string); ok {
				return name != "" && textnorm.FoldAlnum(attr) == name
			}
		}
		return len(campuses) == 1
	}
}

func isService(eventName string, names []string) bool {
	folded := textnorm.FoldAlnum(eventName)
	for _, n := range names {
		if n = textnorm.FoldAlnum(n); n != "" && strings.Contains(folded, n) {
			return true
		}
	}
	return false
}

// pickService returns the service to work on and the one after it. date is
// empty for the next service, else YYYY-MM-DD.
func (s *session) pickService(date string) (current ctapi.Event, next *ctapi.Event, err error) {
	from := time.Now()
	if date != "" {
		if from, err = time.ParseInLocation("2006-01-02", date, s.loc); err != nil {
			return current, nil, fmt.Errorf("--date %q: Datum im Format JJJJ-MM-TT angeben", date)
		}
	}
	services, err := s.campusServices(from)
	if err != nil {
		return current, nil, err
	}
	index := 0
	if date != "" {
		var sameDay []string
		var indexes []int
		for i, e := range services {
			if start := e.StartDate.In(s.loc); start.Format("2006-01-02") == date {
				sameDay = append(sameDay, start.Format("15:04")+" Uhr "+e.Name)
				indexes = append(indexes, i)
			}
		}
		chosen := 0
		switch {
		case len(sameDay) == 0:
			return current, nil, fmt.Errorf("am %s gibt es in ChurchTools keinen Gottesdienst für %s", from.Format("02.01.2006"), s.campus.Settings.CampusName)
		case len(sameDay) > 1 && interactive():
			if chosen, err = choose("Mehrere Gottesdienste an diesem Tag:", sameDay); err != nil {
				return current, nil, err
			}
		case len(sameDay) > 1:
			fmt.Fprintf(os.Stderr, "Warnung: Mehrere Gottesdienste an diesem Tag, verwendet wird: %s\n", textnorm.Printable(sameDay[0]))
		}
		index = indexes[chosen]
	}
	if index >= len(services) {
		return current, nil, fmt.Errorf("kein Gottesdienst für %s in den nächsten %d Tagen gefunden (gesucht: Termine mit %s im Namen; änderbar als service_names in den Einstellungen)",
			s.campus.Settings.CampusName, searchDays, strings.Join(s.campus.Settings.ServiceNames, " oder "))
	}
	if index+1 < len(services) {
		next = &services[index+1]
	}
	return services[index], next, nil
}

// toService converts an event and looks up who preaches.
func (s *session) toService(e ctapi.Event, services []ctapi.Service) deck.Service {
	result := deck.Service{Name: e.Name, Start: e.StartDate.In(s.loc), Confirmed: true}
	prefix := textnorm.FoldAlnum(s.campus.Settings.PreacherService)
	preaching := map[int]bool{}
	for _, svc := range services {
		preaching[svc.ID] = prefix != "" && strings.HasPrefix(textnorm.FoldAlnum(svc.Name), prefix)
	}
	var names []string
	for _, slot := range e.EventServices {
		state, ok := slot.State()
		if !ok || state == ctapi.SlotOpen || !preaching[slot.ServiceID] {
			continue
		}
		names = append(names, slot.DisplayName())
		result.Confirmed = result.Confirmed && state == ctapi.SlotConfirmed
	}
	result.Preacher = strings.Join(names, " und ")
	return result
}
