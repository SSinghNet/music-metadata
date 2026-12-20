package listenbrainz

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPopularity(t *testing.T) {
	var method, path, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		method, path, body = r.Method, r.URL.Path, string(raw)
		w.Write([]byte(`[{"release_group_mbid":"b1","total_listen_count":1781830,"total_user_count":25280}]`))
	}))
	defer srv.Close()

	got, err := New(srv.URL, srv.URL, "").ReleaseGroupPopularity(context.Background(), "b1")
	if err != nil || *got.ListenCount != 1781830 || *got.ListenerCount != 25280 {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	if method != "POST" || path != "/popularity/release-group" || body != `{"release_group_mbids":["b1"]}` {
		t.Fatalf("request = %s %s %s", method, path, body)
	}
}

func TestPopularityWithoutListensIsNil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`[{"artist_mbid":"a1","total_listen_count":null,"total_user_count":null}]`))
	}))
	defer srv.Close()
	got, err := New(srv.URL, srv.URL, "").ArtistPopularity(context.Background(), "a1")
	if err != nil || got.ListenCount != nil {
		t.Fatalf("got=%+v err=%v", got, err)
	}
}
