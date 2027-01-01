package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	grpcmetadata "google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	"github.com/SSinghNet/music-metadata/internal/httpx"
	"github.com/SSinghNet/music-metadata/internal/metadata"
)

type fakeService struct {
	Service
	err     error
	search  *pb.SearchRequest
	match   *pb.MatchReleaseRequest
	expires bool

	background bool
}

func (f *fakeService) Search(ctx context.Context, req *pb.SearchRequest) (*pb.SearchResponse, error) {
	_, f.expires = ctx.Deadline()
	f.background = httpx.IsBackground(ctx)
	f.search = req
	return &pb.SearchResponse{TotalArtists: 1}, f.err
}

func (f *fakeService) GetLabel(_ context.Context, id string) (*pb.LabelDetails, error) {
	return &pb.LabelDetails{Id: id}, f.err
}

func (f *fakeService) GetRelease(_ context.Context, id, editionID string) (*pb.Release, error) {
	return &pb.Release{Id: id, Edition: &pb.Edition{Id: editionID}}, f.err
}

func (f *fakeService) ListEditions(_ context.Context, releaseID string) ([]*pb.EditionSummary, error) {
	return []*pb.EditionSummary{{Id: "first", Title: releaseID}}, f.err
}

func (f *fakeService) GetTrack(_ context.Context, id string) (*pb.Recording, error) {
	return &pb.Recording{Id: id}, f.err
}

func (f *fakeService) MatchRelease(_ context.Context, req *pb.MatchReleaseRequest) (*pb.MatchReleaseResponse, error) {
	f.match = req
	return &pb.MatchReleaseResponse{}, f.err
}

func start(t *testing.T, service Service) (pb.MetadataServiceClient, string) {
	t.Helper()
	listener := bufconn.Listen(1 << 20)
	srv := NewGRPC(service)
	go srv.Serve(listener)
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///test", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	gateway, err := NewGateway(t.Context(), conn)
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(gateway)
	t.Cleanup(web.Close)
	return pb.NewMetadataServiceClient(conn), web.URL
}

func TestErrorCodes(t *testing.T) {
	for _, test := range []struct {
		want codes.Code
		err  error
	}{
		{codes.InvalidArgument, fmt.Errorf("%w: bad", metadata.ErrInvalid)},
		{codes.NotFound, httpx.ErrNotFound},
		{codes.DeadlineExceeded, errors.Join(context.DeadlineExceeded, &httpx.StatusError{Code: 503})},
		{codes.Canceled, context.Canceled},
		{codes.Unavailable, &httpx.StatusError{Code: 503}},
		{codes.Unavailable, &httpx.StatusError{Code: 429}},
		{codes.Unavailable, &httpx.StatusError{Code: 403}},
		{codes.Internal, &httpx.StatusError{Code: 400}},
	} {
		want, err := test.want, test.err
		client, _ := start(t, &fakeService{err: err})
		_, got := client.GetRelease(context.Background(), &pb.GetReleaseRequest{Id: "x"})
		if status.Code(got) != want {
			t.Errorf("%v: code = %v, want %v", err, status.Code(got), want)
		}
	}
}

type brokenCatalog struct{ metadata.Catalog }

type brokenService struct{ Service }

func TestAPanicFailsOnlyItsOwnCall(t *testing.T) {
	const id = "a74b1b7f-71a5-4011-9441-d0b5e4122711"
	for name, service := range map[string]Service{
		"in the call":             brokenService{},
		"in the call's goroutine": metadata.NewService(brokenCatalog{}),
	} {
		t.Run(name, func(t *testing.T) {
			client, url := start(t, service)
			_, artistErr := client.GetArtist(t.Context(), &pb.GetArtistRequest{Id: id})
			_, searchErr := client.Search(t.Context(), &pb.SearchRequest{Query: "x"})
			_, trackErr := client.Search(t.Context(), &pb.SearchRequest{Query: "x", Types: []pb.EntityType{pb.EntityType_ENTITY_TYPE_TRACK}})
			for _, err := range []error{artistErr, searchErr, trackErr} {
				if status.Code(err) != codes.Internal || status.Convert(err).Message() != "internal error" {
					t.Errorf("grpc: %v", err)
				}
			}
			for _, path := range []string{"/v1/artists/" + id, "/v1/search?query=x"} {
				if code, body := request(t, "GET", url+path, ""); code != 500 || !strings.Contains(body, `"internal error"`) {
					t.Errorf("http %s: %d %s", path, code, body)
				}
			}
			if code, body := request(t, "GET", url+"/healthz", ""); code != 200 {
				t.Errorf("healthz: %d %s", code, body)
			}
		})
	}
}

func TestOnlyTheBackgroundKeyMakesACallBackground(t *testing.T) {
	service := &fakeService{}
	client, url := start(t, service)
	for name, test := range map[string]struct {
		pairs []string
		want  bool
	}{
		"background":  {[]string{"music-priority", "background"}, true},
		"no key":      {nil, false},
		"interactive": {[]string{"music-priority", "interactive"}, false},
		"unknown":     {[]string{"music-priority", "low"}, false},
		"empty":       {[]string{"music-priority", ""}, false},
		"other key":   {[]string{"priority", "background"}, false},
	} {
		ctx := grpcmetadata.AppendToOutgoingContext(t.Context(), test.pairs...)
		if _, err := client.Search(ctx, &pb.SearchRequest{Query: "x"}); err != nil {
			t.Fatal(err)
		}
		if service.background != test.want {
			t.Errorf("%s: background = %v", name, service.background)
		}
	}
	service.background = true
	if code, _ := request(t, "GET", url+"/v1/search?query=x", ""); code != 200 || service.background {
		t.Errorf("gateway: code = %d, background = %v", code, service.background)
	}
}

func request(t *testing.T, method, url, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func TestHTTPRoutes(t *testing.T) {
	service := &fakeService{}
	_, url := start(t, service)

	code, body := request(t, "GET", url+"/v1/search?query=ok+computer&types=ENTITY_TYPE_RELEASE&page_size=5", "")
	if code != 200 || !strings.Contains(body, `"total_artists"`) || service.search.Query != "ok computer" ||
		service.search.Types[0] != pb.EntityType_ENTITY_TYPE_RELEASE || service.search.PageSize != 5 {
		t.Errorf("search: %d %s %v", code, body, service.search)
	}
	if !service.expires {
		t.Error("request without a deadline was not given one")
	}
	if code, body = request(t, "GET", url+"/v1/releases/abc", ""); code != 200 || !strings.Contains(body, `"abc"`) {
		t.Errorf("release: %d %s", code, body)
	}
	if _, body = request(t, "GET", url+"/v1/releases/abc?edition_id=def", ""); !strings.Contains(body, `"def"`) {
		t.Errorf("edition: %s", body)
	}
	if code, body = request(t, "GET", url+"/v1/releases/abc/editions", ""); code != 200 || !strings.Contains(body, `"first"`) || !strings.Contains(body, `"abc"`) {
		t.Errorf("editions: %d %s", code, body)
	}
	if code, body = request(t, "GET", url+"/v1/tracks/ghi", ""); code != 200 || !strings.Contains(body, `"ghi"`) {
		t.Errorf("track: %d %s", code, body)
	}
	if code, body = request(t, "GET", url+"/v1/labels/jkl", ""); code != 200 || !strings.Contains(body, `"jkl"`) {
		t.Errorf("label: %d %s", code, body)
	}
	code, body = request(t, "POST", url+"/v1/releases:match", `{"title":"Igor","artists":["Tyler, The Creator"],"kind":"RELEASE_KIND_ALBUM"}`)
	if code != 200 || service.match.GetTitle() != "Igor" {
		t.Errorf("match: %d %s", code, body)
	}
	if code, body = request(t, "GET", url+"/healthz", ""); code != 200 {
		t.Errorf("healthz: %d %s", code, body)
	}
	service.err = httpx.ErrNotFound
	if code, _ = request(t, "GET", url+"/v1/releases/abc", ""); code != 404 {
		t.Errorf("missing release: %d", code)
	}
	if code, _ = request(t, "GET", url+"/v1/releases/abc/editions", ""); code != 404 {
		t.Errorf("editions of a missing release: %d", code)
	}
	if code, _ = request(t, "GET", url+"/v1/tracks/ghi", ""); code != 404 {
		t.Errorf("missing track: %d", code)
	}
	if code, _ = request(t, "GET", url+"/v1/labels/jkl", ""); code != 404 {
		t.Errorf("missing label: %d", code)
	}
}

func TestOversizedRequestsAreRejected(t *testing.T) {
	service := &fakeService{}
	client, url := start(t, service)
	title := strings.Repeat("a", maxRequestBytes)
	if _, err := client.MatchRelease(t.Context(), &pb.MatchReleaseRequest{Title: title}); status.Code(err) != codes.ResourceExhausted {
		t.Errorf("grpc: %v", err)
	}
	if code, _ := request(t, "POST", url+"/v1/releases:match", `{"title":"`+title+`"}`); code != 400 {
		t.Errorf("http: %d", code)
	}
	if service.match != nil {
		t.Error("the service was called")
	}
}

func TestInvalidTextInTheURLIsABadRequest(t *testing.T) {
	service := &fakeService{}
	_, url := start(t, service)
	for path, want := range map[string]int{
		"/v1/search?query=%ff":        400,
		"/v1/releases/%ff":            400,
		"/v1/search?query=%zz":        400,
		"/v1/search?query=Bj%C3%B6rk": 200,
		"/v1/releases/Bj%C3%B6rk":     200,
	} {
		service.search = nil
		if code, body := request(t, "GET", url+path, ""); code != want {
			t.Errorf("%s: %d %s", path, code, body)
		}
		if want == 400 && service.search != nil {
			t.Errorf("%s: the service was called", path)
		}
	}
}

func TestAFormIsNotReadAsAQuery(t *testing.T) {
	service := &fakeService{}
	_, url := start(t, service)
	post := func(path, override, body string) int {
		req, err := http.NewRequestWithContext(t.Context(), "POST", url+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if override != "" {
			req.Header.Set("X-HTTP-Method-Override", override)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for _, override := range []string{"", "GET"} {
		for _, query := range []string{"query=x", "query=%ff"} {
			if code := post("/v1/search", override, query); code != 501 || service.search != nil {
				t.Errorf("%s with override %q: %d %v", query, override, code, service.search)
			}
		}
	}
	if code := post("/v1/releases:match", "", `{"title":"Igor"}`); code != 200 || service.match.GetTitle() != "Igor" {
		t.Errorf("JSON sent as a form: %d %v", code, service.match)
	}
}
