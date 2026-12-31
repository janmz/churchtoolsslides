package parish

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/janmz/churchtools-utilities/ctapi"
)

// postServer answers /posts with the posts published before the cursor,
// newest first, two per page.
func postServer(t *testing.T, posts []string) (*Source, *[]string) {
	t.Helper()
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/posts" {
			http.Error(w, `{"message":"verboten"}`, http.StatusForbidden)
			return
		}
		q := r.URL.Query()
		requests = append(requests, q.Get("before")+" "+q.Get("last_post_identifier"))
		if q.Get("campus_ids[]") != "1" {
			t.Errorf("campus: %s", r.URL)
		}
		before, err := time.Parse(time.RFC3339, q.Get("before"))
		if err != nil {
			t.Errorf("before: %s", r.URL)
		}
		var page []string
		for _, p := range posts {
			if published := between(p, `"publishedDate":"`, `"`); published != "" {
				if at, _ := time.Parse(time.RFC3339, published); !at.Before(before) && !(at.Equal(before) && between(p, `"guid":"`, `"`) < q.Get("last_post_identifier")) {
					continue
				}
			}
			if page = append(page, p); len(page) == 2 {
				break
			}
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[`+strings.Join(page, ",")+`]}`)
	}))
	t.Cleanup(srv.Close)
	s := &Source{Client: ctapi.NewClient(srv.URL, "token", "", ""), Loc: berlin, CampusID: 1}
	return s, &requests
}

func between(s, start, end string) string {
	_, rest, ok := strings.Cut(s, start)
	if !ok {
		return ""
	}
	value, _, _ := strings.Cut(rest, end)
	return value
}

func post(guid, title, published, extra string) string {
	return fmt.Sprintf(`{"guid":%q,"title":%q,"content":"Text %s","publishedDate":%q%s}`, guid, title, guid, published, extra)
}

func TestLatestPost(t *testing.T) {
	posts := []string{
		post("g6", "Gemeinde-News Januar", "2027-01-10T10:00:00Z", ""), // after the service
		post("g5", "Kaffeeplan", "2026-12-28T10:00:00Z", ""),
		post("g4", "Gemeinde-News kurz", "2026-12-27T10:00:00Z", `,"expirationDate":"2026-12-30T00:00:00Z"`),
		post("g3", "Geburtstagskinder im Dezember", "2026-12-01T10:00:00Z", ""),
		post("g2", "gemeinde-news  Dezember", "2026-11-27T17:11:39Z", ""),
		post("g1", "Gemeinde-News November", "2026-10-30T18:55:23Z", ""),
	}
	s, requests := postServer(t, posts)
	service := time.Date(2027, 1, 3, 14, 0, 0, 0, berlin)
	// The search for posts on later pages needs postsPerPage = 2.
	found, err := s.latestPosts(service, 2, []string{"Gemeinde-News *", "Geburtstagskinder*"})
	if err != nil {
		t.Fatal(err)
	}
	if p := found[1]; p == nil || p.Title != "Geburtstagskinder im Dezember" {
		t.Errorf("birthdays: %+v", p)
	}
	if p := found[0]; p == nil || p.Title != "gemeinde-news  Dezember" || p.Content != "Text g2" || p.Published.Format("02.01.06 15:04") != "27.11.26 18:11" {
		t.Fatalf("%+v", p)
	}
	if len(*requests) != 2 || !strings.HasSuffix((*requests)[1], " g4") {
		t.Errorf("requests: %q", *requests)
	}

	// None before the service: too old or no fitting title.
	if found, err := s.latestPosts(time.Date(2026, 11, 30, 0, 0, 0, 0, berlin), 2, []string{"Geburtstagskinder*"}); err != nil || found[0] != nil {
		t.Errorf("%+v, %v", found, err)
	}
	if found, err := s.latestPosts(time.Date(2027, 6, 1, 0, 0, 0, 0, berlin), 2, []string{"Gemeinde-News *"}); err != nil || found[0] != nil {
		t.Errorf("older than %v: %+v, %v", maxPostAge, found, err)
	}
}
