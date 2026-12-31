package parish

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/janmz/churchtools-slides/internal/news"
)

// Post is a post ("Beitrag") of the campus.
type Post struct {
	Title     string
	Content   string // Markdown
	Published time.Time
}

// Limits of the search for a post: ChurchTools returns the newest first.
const (
	postsPerPage = 100
	maxPostPages = 5
	maxPostAge   = 120 * 24 * time.Hour
)

type apiPost struct {
	GUID            string  `json:"guid"`
	Title           string  `json:"title"`
	Content         *string `json:"content"`
	PublishedDate   *string `json:"publishedDate"`
	PublicationDate *string `json:"publicationDate"`
	ExpirationDate  *string `json:"expirationDate"`
}

func postTime(value *string) (time.Time, bool) {
	if value == nil || *value == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, *value)
	return t, err == nil
}

// LatestPosts returns for each pattern the newest post of the campus whose
// title fits it (see news.MatchTitle), published before a point in time and
// not expired then; nil = none in the last months.
func (s *Source) LatestPosts(before time.Time, patterns ...string) ([]*Post, error) {
	return s.latestPosts(before, postsPerPage, patterns)
}

func (s *Source) latestPosts(before time.Time, perPage int, patterns []string) ([]*Post, error) {
	found := make([]*Post, len(patterns))
	missing := len(patterns)
	query := url.Values{"limit": {strconv.Itoa(perPage)}, "before": {before.UTC().Format(time.RFC3339)}}
	if s.CampusID != 0 {
		query.Set("campus_ids[]", strconv.Itoa(s.CampusID))
	}
	oldest := before.Add(-maxPostAge)
	for range maxPostPages {
		body, err := s.Client.GetAPI("/posts", query)
		if err != nil {
			return nil, fmt.Errorf("beiträge nicht lesbar: %w", err)
		}
		var page struct {
			Data []apiPost `json:"data"`
		}
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, fmt.Errorf("beiträge nicht lesbar: %w", err)
		}
		for _, p := range page.Data {
			published, ok := postTime(p.PublishedDate)
			if !ok {
				published, ok = postTime(p.PublicationDate)
			}
			if !ok || published.After(before) {
				continue
			}
			if published.Before(oldest) {
				return found, nil
			}
			if expires, ok := postTime(p.ExpirationDate); ok && !expires.After(before) || p.Content == nil {
				continue
			}
			for i, pattern := range patterns {
				if found[i] == nil && news.MatchTitle(pattern, p.Title) {
					found[i] = &Post{Title: p.Title, Content: *p.Content, Published: published.In(s.Loc)}
					if missing--; missing == 0 {
						return found, nil
					}
				}
			}
		}
		if len(page.Data) < perPage {
			return found, nil
		}
		// The next page starts after the last post of this one.
		last := page.Data[len(page.Data)-1]
		published, ok := postTime(last.PublishedDate)
		if !ok || last.GUID == "" {
			return found, nil
		}
		query.Set("before", published.UTC().Format(time.RFC3339))
		query.Set("last_post_identifier", last.GUID)
	}
	return found, nil
}
