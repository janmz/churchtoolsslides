package kirchenjahr

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

// server mimics the structure of the web site.
func server(t *testing.T) *Client {
	t.Helper()
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		link := `<a class="day-circle " href="%s" data-holiday-color-code="#fff" data-holiday-date="%s" data-holiday-title="%s" style="x"><div></div> </a>`
		fmt.Fprintf(w, link, srv.URL+"/advent/", "20.12.2026", "4. Sonntag im Advent")
		fmt.Fprintf(w, link, srv.URL+"/vesper/", "24.12.2026", "Christvesper")
		fmt.Fprintf(w, link, srv.URL+"/nacht/", "24.12.2026", "Christnacht &amp; mehr")
		fmt.Fprintf(w, link, "https://example.org/x/", "27.12.2026", "Fremd")
	})
	mux.HandleFunc("/advent/", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<h3 class="h"> <span data-tippy-content="Die Wochensprüche …">Spruch der Woche</span></h3><div class="a b"> "Freuet euch! Der Herr ist nahe!" | <a class="" href="x"><span>Phil 4,4.5b</span><span class="sr-only new-tab-hint">, neuer Tab</span></a></div></div><h3><span>Psalm der Woche</span></h3><div>Ps 1</div>`)
	})
	mux.HandleFunc("/vesper/", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<h3><span>Spruch des Tages</span></h3><div class="c">"Fürchtet euch nicht &#8211; heute!" | <a><span>Lk 2,10</span></a></div>`)
	})
	mux.HandleFunc("/nacht/", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html></html>") })
	return NewClient(srv.URL + "/")
}

func day(d int) time.Time {
	return time.Date(2026, 12, d, 23, 30, 0, 0, time.FixedZone("CET", 3600))
}

func TestVerse(t *testing.T) {
	c := server(t)
	for _, tt := range []struct {
		day, options int
		want         Verse
	}{
		{20, 1, Verse{"Freuet euch! Der Herr ist nahe!", "Phil 4,4.5b"}},
		{23, 1, Verse{"Freuet euch! Der Herr ist nahe!", "Phil 4,4.5b"}}, // weekday: Sunday before
		{24, 2, Verse{"Fürchtet euch nicht – heute!", "Lk 2,10"}},
	} {
		days, err := c.Days(day(tt.day))
		if err != nil || len(days) != tt.options {
			t.Fatalf("day %d: %v, %v", tt.day, days, err)
		}
		if got, err := c.Verse(days[0]); err != nil || got != tt.want {
			t.Errorf("day %d: %+v, %v", tt.day, got, err)
		}
	}
}

func TestErrors(t *testing.T) {
	c := server(t)
	if _, err := c.Days(day(6)); err == nil {
		t.Error("unknown day accepted")
	}
	days, _ := c.Days(day(24))
	if _, err := c.Verse(days[1]); err == nil {
		t.Error("page without verse accepted")
	}
	days, _ = c.Days(day(27))
	if _, err := c.Verse(days[0]); err == nil {
		t.Error("foreign host accepted")
	}
}

func TestRedirectToOtherHost(t *testing.T) {
	called := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer other.Close()
	site := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer site.Close()
	if _, err := NewClient(site.URL + "/").Days(day(20)); err == nil || called {
		t.Errorf("redirect followed: %v, %v", called, err)
	}
}

// TestLive checks the real web site: CT_SLIDES_LIVE=1 go test ./internal/kirchenjahr
func TestLive(t *testing.T) {
	if os.Getenv("CT_SLIDES_LIVE") != "1" {
		t.Skip("CT_SLIDES_LIVE nicht gesetzt")
	}
	c := NewClient(BaseURL)
	days, err := c.Days(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	verse, err := c.Verse(days[0])
	if err != nil || verse.Reference == "" {
		t.Fatalf("%+v, %v", verse, err)
	}
	t.Logf("%s: %+v", days[0].Title, verse)
}
