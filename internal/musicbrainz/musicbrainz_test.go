package musicbrainz

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/SSinghNet/music-metadata/internal/httpx"
)

func recorded(t *testing.T, body string) (*Client, *url.URL) {
	t.Helper()
	seen := &url.URL{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = *r.URL
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return NewWithHTTP(srv.URL, httpx.New(httpx.Options{})), seen
}

func TestEscapeNeutralisesLuceneSyntax(t *testing.T) {
	for in, want := range map[string]string{
		"AC/DC":                  `ac\/dc`,
		"Who? (Live) OR artist:": `who\? \(live\) or artist\:`,
		"Mumford & Sons":         `mumford \& sons`,
		"NOT":                    "not",
	} {
		if got := Escape(in); got != want {
			t.Errorf("Escape(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSearchesSendComposedAccents(t *testing.T) {
	c, seen := recorded(t, `{"artists":[],"release-groups":[],"recordings":[],"releases":[]}`)
	ctx := context.Background()
	decomposed := "Blo\u0301mi"
	artists := ArtistFilter{Names: []string{decomposed}}
	for name, search := range map[string]func() error{
		"artists":        func() error { _, err := c.SearchArtists(ctx, decomposed, 1, 0); return err },
		"release groups": func() error { _, err := c.SearchReleaseGroups(ctx, decomposed, nil, 1, 0); return err },
		"recordings":     func() error { _, err := c.SearchRecordings(ctx, decomposed, 1, 0); return err },
		"artist match":   func() error { _, err := c.FindArtists(ctx, decomposed); return err },
		"album match":    func() error { _, err := c.FindReleaseGroups(ctx, decomposed, artists); return err },
		"track match":    func() error { _, err := c.FindRecordings(ctx, decomposed, artists); return err },
		"editions":       func() error { _, err := c.FindEditions(ctx, "x", decomposed); return err },
	} {
		if err := search(); err != nil {
			t.Fatal(err)
		}
		query := seen.Query().Get("query")
		if !strings.Contains(query, "bl\u00f3mi") || strings.Contains(query, "\u0301") {
			t.Errorf("%s: query = %+q", name, query)
		}
	}
}

func TestSearchReleaseGroups(t *testing.T) {
	c, seen := recorded(t, `{"count":39,"offset":0,"release-groups":[{"id":"b1392450-e666-3926-a536-22c65f834433","score":100,"title":"OK Computer","first-release-date":"1997-05-21","primary-type":"Album","artist-credit":[{"name":"Radiohead","artist":{"id":"a74b1b7f-71a5-4011-9441-d0b5e4122711","name":"Radiohead","aliases":[{"name":"r/head","type":"Search hint","primary":null}]}}]}]}`)
	page, err := c.SearchReleaseGroups(context.Background(), "ok computer", nil, 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 39 || page.Items[0].Title != "OK Computer" || page.Items[0].ArtistCredit[0].Artist.Aliases[0].Name != "r/head" {
		t.Fatalf("page = %+v", page)
	}
	q := seen.Query()
	if seen.Path != "/release-group" || q.Get("limit") != "10" || q.Get("offset") != "20" || q.Get("fmt") != "json" {
		t.Fatalf("url = %s", seen)
	}
}

func TestSearchReleaseGroupsFindsWordsInTheTitleOrArtist(t *testing.T) {
	c, seen := recorded(t, `{"count":0,"release-groups":[]}`)
	any := func(word string) string {
		return "(artist:(" + word + ")^3 OR creditname:(" + word + ")^3 OR (releasegroup:(" + word + ")^5 AND NOT artist:(" + word + ")))"
	}
	for text, want := range map[string]string{
		"Burial":          "(" + any("burial") + ") OR (burial)",
		"OK Computer":     "(" + any("ok") + " AND " + any("computer") + ") OR (ok computer)",
		"Burial Untrue":   "(" + any("burial") + " AND " + any("untrue") + ") OR (burial untrue)",
		"Black & White":   "(" + any("black") + " AND " + any("white") + `) OR (black \& white)`,
		`AC/DC x) OR (y`:  "(" + any(`ac\/dc`) + " AND " + any(`x\)`) + " AND " + any("or") + " AND " + any(`\(y`) + `) OR (ac\/dc x\) or \(y)`,
		"!!!":             "(" + any(`\!\!\!`) + `) OR (\!\!\!)`,
		"\u6771\u4eac  7": "(" + any("\u6771\u4eac") + " AND " + any("7") + ") OR (\u6771\u4eac  7)",
	} {
		for filter, types := range map[string][]string{
			"":                               nil,
			" AND primarytype:(album)":       {"album"},
			" AND primarytype:(ep)":          {"ep"},
			" AND primarytype:(single)":      {"single"},
			" AND primarytype:(album OR ep)": {"album", "ep"},
		} {
			if _, err := c.SearchReleaseGroups(t.Context(), text, types, 10, 0); err != nil {
				t.Fatal(err)
			}
			whole := want
			if filter != "" {
				whole = "(" + want + ")" + filter
			}
			if got := seen.Query().Get("query"); got != whole {
				t.Errorf("%q %v: query = %s, want %s", text, types, got, whole)
			}
		}
	}
}

func TestMatchingSearchesKeepTitlesAndArtistsApart(t *testing.T) {
	c, seen := recorded(t, `{"artists":[],"release-groups":[],"recordings":[],"releases":[]}`)
	named := ArtistFilter{Names: []string{"AC/DC", "Burial"}}
	const names = `(artist:(ac\/dc) OR creditname:(ac\/dc) OR artist:(burial) OR creditname:(burial))`
	for name, tc := range map[string]struct {
		search func() error
		want   string
	}{
		"album by name": {func() error { _, err := c.FindReleaseGroups(t.Context(), "Untrue (Live)", named); return err },
			`releasegroup:(untrue \(live\)) AND ` + names},
		"album by artist ID": {func() error {
			_, err := c.FindReleaseGroups(t.Context(), "Untrue", ArtistFilter{Names: named.Names, IDs: []string{"a", "b"}})
			return err
		}, "releasegroup:(untrue) AND arid:(a OR b)"},
		"albums by ID": {func() error { _, err := c.FindReleaseGroupsByID(t.Context(), []string{"a", "b"}); return err },
			"rgid:(a OR b)"},
		"track": {func() error { _, err := c.FindRecordings(t.Context(), "Archangel", named); return err },
			"recording:(archangel) AND " + names + " AND status:official AND NOT secondarytype:live"},
	} {
		if err := tc.search(); err != nil {
			t.Fatal(err)
		}
		if got := seen.Query().Get("query"); got != tc.want {
			t.Errorf("%s: query = %s, want %s", name, got, tc.want)
		}
	}
}

func TestSearchRecordingsFindsEveryWordInTheTitleOrArtist(t *testing.T) {
	c, seen := recorded(t, `{"count":20,"recordings":[{"id":"4a7fea2e-545b-4c63-bc9a-9943cc3a29d7","title":"Airbag","first-release-date":"1997-05-21","artist-credit":[{"name":"Radiohead"}],"releases":[{"id":"r1","status":"Official","date":"1997-05-21","release-group":{"id":"g1","primary-type":"Album"}}]}]}`)
	page, err := c.SearchRecordings(t.Context(), "Airbag", 10, 20)
	if err != nil || page.Total != 20 || page.Items[0].Releases[0].ReleaseGroup.PrimaryType != "Album" {
		t.Fatalf("page = %+v, err = %v", page, err)
	}
	if q := seen.Query(); seen.Path != "/recording" || q.Get("limit") != "10" || q.Get("offset") != "20" {
		t.Errorf("url = %s", seen)
	}
	any := func(word string) string {
		return "(recording:(" + word + ") OR artist:(" + word + ") OR creditname:(" + word + "))"
	}
	for text, want := range map[string]string{
		"Airbag Radiohead":   any("airbag") + " AND " + any("radiohead"),
		"Black & White":      any("black") + " AND " + any("white"),
		`AC/DC x) OR (y`:     any(`ac\/dc`) + " AND " + any(`x\)`) + " AND " + any("or") + " AND " + any(`\(y`),
		"!!!":                any(`\!\!\!`),
		"  \u6771\u4eac  7 ": any("\u6771\u4eac") + " AND " + any("7"),
	} {
		if _, err := c.SearchRecordings(t.Context(), text, 1, 0); err != nil {
			t.Fatal(err)
		}
		if got := seen.Query().Get("query"); got != want+" AND status:official" {
			t.Errorf("%q: query = %s, want %s", text, got, want)
		}
	}
}

func TestReleaseParsesTracksAndNullLabel(t *testing.T) {
	c, _ := recorded(t, `{"id":"d339ba4d-0e44-4d2d-bc7a-b8078c072da9","barcode":null,"label-info":[{"catalog-number":"XLCD781","label":null}],"media":[{"position":1,"format":"CD","tracks":[{"position":1,"number":"1","title":"Airbag","length":284400,"recording":{"id":"4a7fea2e-545b-4c63-bc9a-9943cc3a29d7"}},{"position":2,"number":"2","title":"Paranoid Android","length":null}]}]}`)
	r, err := c.Release(context.Background(), "d339ba4d-0e44-4d2d-bc7a-b8078c072da9")
	if err != nil {
		t.Fatal(err)
	}
	if r.LabelInfo[0].Label != nil || r.Media[0].Tracks[0].Length != 284400 || r.Media[0].Tracks[1].Length != 0 {
		t.Fatalf("release = %+v", r)
	}
}

func TestLabelParsesItsRelations(t *testing.T) {
	c, seen := recorded(t, `{"id":"e0ecd909-0477-485f-80dc-3c27ea4837ca","name":"Republic Records","country":"US","life-span":{"begin":"1994-08-02","end":null,"ended":false},"relations":[{"type":"label ownership","direction":"backward","begin":null,"end":null,"ended":false,"label":{"id":"b1","name":"UMG Recordings, Inc."}},{"type":"official site","direction":"forward","ended":false,"url":{"resource":"https://www.republicrecords.com/"}}]}`)
	label, err := c.Label(t.Context(), "e0ecd909-0477-485f-80dc-3c27ea4837ca")
	if err != nil {
		t.Fatal(err)
	}
	if seen.Path != "/label/e0ecd909-0477-485f-80dc-3c27ea4837ca" || seen.Query().Get("inc") != "label-rels url-rels" {
		t.Errorf("url = %s", seen)
	}
	owner, site := label.Relations[0], label.Relations[1]
	if label.Country != "US" || label.LifeSpan.Begin != "1994-08-02" || owner.Direction != "backward" || owner.Label.Name != "UMG Recordings, Inc." || site.Label != nil || site.URL.Resource == "" {
		t.Errorf("label = %+v", label)
	}
}

func TestArtistReleaseGroupsFiltersByType(t *testing.T) {
	c, seen := recorded(t, `{"release-group-count":418,"release-groups":[{"title":"The Bends"}]}`)
	page, err := c.ArtistReleaseGroups(context.Background(), "a74b1b7f-71a5-4011-9441-d0b5e4122711", []string{"album", "ep"}, 25, 0)
	if err != nil || page.Total != 418 || seen.Query().Get("type") != "album|ep" {
		t.Fatalf("page=%+v err=%v url=%s", page, err, seen)
	}
}

func TestArtistFilterUsesIDsWhenResolved(t *testing.T) {
	c, seen := recorded(t, `{"release-groups":[]}`)
	for _, test := range []struct {
		filter ArtistFilter
		want   string
	}{
		{ArtistFilter{Names: []string{"AC/DC"}}, `releasegroup:(x) AND (artist:(ac\/dc) OR creditname:(ac\/dc))`},
		{ArtistFilter{Names: []string{"AC/DC"}, IDs: []string{"a1", "a2"}}, `releasegroup:(x) AND arid:(a1 OR a2)`},
	} {
		if _, err := c.FindReleaseGroups(context.Background(), "x", test.filter); err != nil {
			t.Fatal(err)
		}
		if got := seen.Query().Get("query"); got != test.want {
			t.Errorf("query = %s, want %s", got, test.want)
		}
	}
}

func TestReleaseReportsItsOwnFrontCover(t *testing.T) {
	for body, want := range map[string]bool{
		`{"id":"x","cover-art-archive":{"artwork":true,"count":2,"front":true,"back":true,"darkened":false}}`:  true,
		`{"id":"x","cover-art-archive":{"artwork":true,"count":1,"front":false,"back":true,"darkened":false}}`: false,
		`{"id":"x"}`: false,
	} {
		c, _ := recorded(t, body)
		r, err := c.Release(context.Background(), "x")
		if err != nil || r.CoverArt.Front != want {
			t.Errorf("%s: front=%v err=%v", body, r.CoverArt.Front, err)
		}
	}
}

func TestRecordingReleasesFetchesEveryPage(t *testing.T) {
	pages := map[string]string{
		"0": `{"release-count":3,"releases":[{"id":"a"},{"id":"b"}]}`,
		"2": `{"release-count":3,"releases":[{"id":"c"}]}`,
	}
	var requests int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Path != "/release" || r.URL.Query().Get("recording") != "x" {
			t.Errorf("url = %s", r.URL)
		}
		w.Write([]byte(pages[r.URL.Query().Get("offset")]))
	}))
	defer srv.Close()
	releases, err := NewWithHTTP(srv.URL, httpx.New(httpx.Options{})).RecordingReleases(context.Background(), "x")
	if err != nil || len(releases) != 3 || releases[2].ID != "c" || requests != 2 {
		t.Fatalf("releases=%v requests=%d err=%v", releases, requests, err)
	}
}

func TestReleaseGroupReleasesIncludeTheirMedia(t *testing.T) {
	c, seen := recorded(t, `{"release-count":1,"releases":[{"id":"a","status":null,"country":null,"media":[{"position":1,"format":"CD","track-count":12},{"position":2,"format":null,"track-count":3}]}]}`)
	releases, err := c.ReleaseGroupReleases(t.Context(), "x")
	if err != nil {
		t.Fatal(err)
	}
	q := seen.Query()
	if seen.Path != "/release" || q.Get("release-group") != "x" || q.Get("inc") != "media" || q.Get("limit") != "100" || q.Has("status") {
		t.Errorf("url = %s", seen)
	}
	if len(releases) != 1 || releases[0].Media[0].TrackCount != 12 || releases[0].Media[1].Format != "" || releases[0].Status != "" {
		t.Errorf("releases = %+v", releases)
	}
}

func TestIncompleteAnswersAreErrors(t *testing.T) {
	ctx := t.Context()
	calls := func(c *Client) map[string]func() error {
		return map[string]func() error{
			"search artists":        func() error { _, err := c.SearchArtists(ctx, "x", 1, 0); return err },
			"search release groups": func() error { _, err := c.SearchReleaseGroups(ctx, "x", nil, 1, 0); return err },
			"search recordings":     func() error { _, err := c.SearchRecordings(ctx, "x", 1, 0); return err },
			"find artists":          func() error { _, err := c.FindArtists(ctx, "x"); return err },
			"find release groups":   func() error { _, err := c.FindReleaseGroups(ctx, "x", ArtistFilter{}); return err },
			"find recordings":       func() error { _, err := c.FindRecordings(ctx, "x", ArtistFilter{}); return err },
			"find editions":         func() error { _, err := c.FindEditions(ctx, "x", "x"); return err },
			"official releases":     func() error { _, err := c.OfficialReleases(ctx, "x"); return err },
			"recording releases":    func() error { _, err := c.RecordingReleases(ctx, "x"); return err },
			"artist release groups": func() error { _, err := c.ArtistReleaseGroups(ctx, "x", nil, 1, 0); return err },
			"artist":                func() error { _, err := c.Artist(ctx, "x"); return err },
			"label":                 func() error { _, err := c.Label(ctx, "x"); return err },
			"release group":         func() error { _, err := c.ReleaseGroup(ctx, "x"); return err },
			"release":               func() error { _, err := c.Release(ctx, "x"); return err },
			"recording":             func() error { _, err := c.Recording(ctx, "x"); return err },
		}
	}
	for _, body := range []string{`{"error":"The MusicBrainz web server is currently busy."}`, `{}`, `null`} {
		c, _ := recorded(t, body)
		for name, call := range calls(c) {
			if err := call(); err == nil || httpx.IsRejected(err) || errors.Is(err, httpx.ErrNotFound) {
				t.Errorf("%s of %s: err = %v", name, body, err)
			}
		}
	}
	c, _ := recorded(t, `{"id":"x","artists":[],"release-groups":[],"recordings":[],"releases":[]}`)
	for name, call := range calls(c) {
		if err := call(); err != nil {
			t.Errorf("%s of an empty answer: %v", name, err)
		}
	}
}

func TestOfficialReleasesFetchesEveryPage(t *testing.T) {
	pages := map[string]string{
		"0": `{"release-count":3,"releases":[{"id":"a"},{"id":"b"}]}`,
		"2": `{"release-count":3,"releases":[{"id":"c"}]}`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/release" || q.Get("release-group") != "x" || q.Get("status") != "official" || q.Get("limit") != "100" || q.Has("inc") {
			t.Errorf("url = %s", r.URL)
		}
		w.Write([]byte(pages[cmp.Or(q.Get("offset"), "0")]))
	}))
	defer srv.Close()
	releases, err := NewWithHTTP(srv.URL, httpx.New(httpx.Options{})).OfficialReleases(t.Context(), "x")
	if err != nil || len(releases) != 3 || releases[2].ID != "c" {
		t.Fatalf("releases=%v err=%v", releases, err)
	}
}
