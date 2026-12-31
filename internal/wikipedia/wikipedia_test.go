package wikipedia

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func summaryFrom(t *testing.T, sitelinks, page string) (Summary, error, string) {
	t.Helper()
	var requested string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wikidata" {
			w.Write([]byte(`{"entities":{"Q1":{"sitelinks":` + sitelinks + `}}}`))
			return
		}
		requested = r.URL.EscapedPath()
		w.Write([]byte(page))
	}))
	defer srv.Close()
	got, err := New(srv.URL+"/wikidata", srv.URL, srv.URL+"/commons", "").Summary(context.Background(), "Q1")
	return got, err, requested
}

func TestSummary(t *testing.T) {
	got, err, path := summaryFrom(t, `{"enwiki":{"title":"AC/DC (band)"}}`,
		`{"type":"standard","extract":"AC/DC are a band.","content_urls":{"desktop":{"page":"https://en.wikipedia.org/wiki/AC/DC"}},"originalimage":{"source":"https://img"}}`)
	if err != nil || got.Text != "AC/DC are a band." || got.OriginalImage != "https://img" || got.PageURL == "" {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if path != "/page/summary/AC%2FDC_%28band%29" {
		t.Fatalf("path = %s", path)
	}
}

func TestSummaryIsEmptyWithoutEnglishPage(t *testing.T) {
	got, err, path := summaryFrom(t, `{}`, `{}`)
	if err != nil || got != (Summary{}) || path != "" {
		t.Fatalf("got=%+v err=%v path=%s", got, err, path)
	}
}

func TestSummaryIgnoresDisambiguationPage(t *testing.T) {
	got, err, _ := summaryFrom(t, `{"enwiki":{"title":"X"}}`, `{"type":"disambiguation","extract":"X may refer to"}`)
	if err != nil || got != (Summary{}) {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}

func TestWikidataErrorIsNotAMissingPage(t *testing.T) {
	for body, failed := range map[string]bool{
		`{"error":{"code":"readonly","info":"The wiki is read-only."}}`: true,
		`{}`:   true,
		`null`: true,
		`{"error":{"code":"no-such-entity","info":"No such entity."}}`: false,
		`{"entities":{"Q1":{"id":"Q1","missing":""}}}`:                 false,
		`{"entities":{"Q1":{"id":"Q1","sitelinks":{}}}}`:               false,
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(body)) }))
		got, err := New(srv.URL, srv.URL, srv.URL, "").Summary(t.Context(), "Q1")
		srv.Close()
		if (err != nil) != failed || got != (Summary{}) {
			t.Errorf("%s: got=%+v err=%v", body, got, err)
		}
	}
}

func TestIncompleteSummaryIsNotAMissingPage(t *testing.T) {
	for page, failed := range map[string]bool{
		`{}`:                             true,
		`null`:                           true,
		`{"extract":"Ana is a singer."}`: true,
		`{"type":"disambiguation","extract":"Ana"}`: false,
		`{"type":"no-extract","extract":""}`:        false,
	} {
		got, err, _ := summaryFrom(t, `{"enwiki":{"title":"Ana"}}`, page)
		if (err != nil) != failed || got != (Summary{}) {
			t.Errorf("%s: got=%+v err=%v", page, got, err)
		}
	}
}
