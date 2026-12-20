package musicbrainz

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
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

func TestSearchReleaseGroups(t *testing.T) {
	c, seen := recorded(t, `{"count":39,"offset":0,"release-groups":[{"id":"b1392450-e666-3926-a536-22c65f834433","score":100,"title":"OK Computer","first-release-date":"1997-05-21","primary-type":"Album","artist-credit":[{"name":"Radiohead","artist":{"id":"a74b1b7f-71a5-4011-9441-d0b5e4122711","name":"Radiohead","aliases":[{"name":"r/head","type":"Search hint","primary":null}]}}]}]}`)
	page, err := c.SearchReleaseGroups(context.Background(), "ok computer", 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 39 || page.Items[0].Title != "OK Computer" || page.Items[0].ArtistCredit[0].Artist.Aliases[0].Name != "r/head" {
		t.Fatalf("page = %+v", page)
	}
	q := seen.Query()
	if seen.Path != "/release-group" || q.Get("query") != "ok computer" || q.Get("limit") != "10" || q.Get("offset") != "20" || q.Get("fmt") != "json" {
		t.Fatalf("url = %s", seen)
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
