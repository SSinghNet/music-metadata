package metadata

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"

	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/SSinghNet/music-metadata/internal/httpx"
	"github.com/SSinghNet/music-metadata/internal/musicbrainz"
)

const (
	artistID    = "a74b1b7f-71a5-4011-9441-d0b5e4122711"
	releaseID   = "b1392450-e666-3926-a536-22c65f834433"
	recordingID = "4a7fea2e-545b-4c63-bc9a-9943cc3a29d7"
)

type fakeCatalog struct {
	Catalog
	artists          musicbrainz.Page[musicbrainz.Artist]
	groups           musicbrainz.Page[musicbrainz.ReleaseGroup]
	recordings       []musicbrainz.Recording
	totalRecordings  int
	trackSearches    int
	recording        musicbrainz.Recording
	allReleases      []musicbrainz.Release
	pagedRecordingID string
	coverArt         musicbrainz.CoverArt
	group            musicbrainz.ReleaseGroup
	official         []musicbrainz.Release
	groupsByArtistID []musicbrainz.ReleaseGroup
	editions         []musicbrainz.Release
	editionsByGroup  map[string][]musicbrainz.Release
	editionLookups   int
	artistLookups    int
	label            musicbrainz.Label
	err              error
	block            chan struct{}
	groupLookups     atomic.Int32
	browsed          bool
	types            []string
	offset           int
}

func (f *fakeCatalog) SearchArtists(_ context.Context, _ string, _, offset int) (musicbrainz.Page[musicbrainz.Artist], error) {
	f.artistLookups++
	f.offset = offset
	return f.artists, f.err
}

func (f *fakeCatalog) SearchReleaseGroups(_ context.Context, _ string, types []string, _, _ int) (musicbrainz.Page[musicbrainz.ReleaseGroup], error) {
	f.groupLookups.Add(1)
	f.types = types
	return f.groups, f.err
}

func (f *fakeCatalog) SearchRecordings(_ context.Context, _ string, _, offset int) (musicbrainz.Page[musicbrainz.Recording], error) {
	f.trackSearches++
	f.offset = offset
	return musicbrainz.Page[musicbrainz.Recording]{Items: f.recordings, Total: f.totalRecordings}, f.err
}

func (f *fakeCatalog) FindReleaseGroups(_ context.Context, _ string, filter musicbrainz.ArtistFilter) ([]musicbrainz.ReleaseGroup, error) {
	if len(filter.IDs) > 0 {
		return f.groupsByArtistID, f.err
	}
	return f.groups.Items, f.err
}

func (f *fakeCatalog) FindArtists(context.Context, string) ([]musicbrainz.Artist, error) {
	f.artistLookups++
	return f.artists.Items, f.err
}

func (f *fakeCatalog) FindReleaseGroupsByID(context.Context, []string) ([]musicbrainz.ReleaseGroup, error) {
	return f.groups.Items, f.err
}

func (f *fakeCatalog) FindEditions(_ context.Context, releaseGroupID, _ string) ([]musicbrainz.Release, error) {
	f.editionLookups++
	return append(slices.Clone(f.editions), f.editionsByGroup[releaseGroupID]...), f.err
}

func (f *fakeCatalog) FindRecordings(context.Context, string, musicbrainz.ArtistFilter) ([]musicbrainz.Recording, error) {
	return f.recordings, f.err
}

func (f *fakeCatalog) Artist(_ context.Context, id string) (musicbrainz.Artist, error) {
	return musicbrainz.Artist{ID: id, Name: "Radiohead"}, f.err
}

func (f *fakeCatalog) Label(context.Context, string) (musicbrainz.Label, error) {
	return f.label, f.err
}

func (f *fakeCatalog) ReleaseGroup(context.Context, string) (musicbrainz.ReleaseGroup, error) {
	f.groupLookups.Add(1)
	if f.block != nil {
		<-f.block
	}
	return f.group, f.err
}

func (f *fakeCatalog) OfficialReleases(context.Context, string) ([]musicbrainz.Release, error) {
	f.browsed = true
	return f.official, nil
}

func (f *fakeCatalog) Release(_ context.Context, id string) (musicbrainz.Release, error) {
	return musicbrainz.Release{ID: id, ReleaseGroup: musicbrainz.ReleaseGroup{ID: releaseID}, CoverArt: f.coverArt}, nil
}

func (f *fakeCatalog) Recording(context.Context, string) (musicbrainz.Recording, error) {
	return f.recording, f.err
}

func (f *fakeCatalog) ReleaseGroupReleases(context.Context, string) ([]musicbrainz.Release, error) {
	return f.group.Releases, f.err
}

func (f *fakeCatalog) RecordingReleases(_ context.Context, id string) ([]musicbrainz.Release, error) {
	f.pagedRecordingID = id
	return f.allReleases, nil
}

func (f *fakeCatalog) ArtistReleaseGroups(_ context.Context, _ string, types []string, _, _ int) (musicbrainz.Page[musicbrainz.ReleaseGroup], error) {
	f.types = types
	return f.groups, f.err
}

type fakeExtra struct {
	source pb.Source
	err    error
}

func (f fakeExtra) Source() pb.Source { return f.source }

func (f fakeExtra) Artist(context.Context, Subject) (*pb.Artist, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &pb.Artist{ListeningStats: &pb.ListeningStats{ListenCount: 5}}, nil
}

func (f fakeExtra) Release(context.Context, Subject) (*pb.Release, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &pb.Release{ListeningStats: &pb.ListeningStats{ListenCount: 5}}, nil
}

func (f fakeExtra) Label(_ context.Context, subject Subject) (*pb.LabelDetails, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &pb.LabelDetails{Description: &pb.SourcedText{Text: "About " + subject.WikidataID}}, nil
}

type brokenExtra struct{ Extra }

func (brokenExtra) Source() pb.Source { return pb.Source_SOURCE_WIKIPEDIA }

type brokenEditionCatalog struct{ fakeCatalog }

func (*brokenEditionCatalog) Release(context.Context, string) (musicbrainz.Release, error) {
	panic("broken")
}

func TestLabelIsDescribed(t *testing.T) {
	wikidata := musicbrainz.Relation{Type: "wikidata"}
	wikidata.URL.Resource = "https://www.wikidata.org/wiki/Q843402"
	catalog := &fakeCatalog{label: musicbrainz.Label{ID: artistID, Name: "Sub Pop", Relations: []musicbrainz.Relation{wikidata}}}
	label, err := NewService(catalog, ListenBrainz{}, fakeExtra{source: pb.Source_SOURCE_WIKIPEDIA}).GetLabel(t.Context(), artistID)
	if err != nil || label.GetDescription().GetText() != "About Q843402" || len(label.GetUnavailableSources()) != 0 {
		t.Errorf("label = %v, %v", label, err)
	}
	label, err = NewService(catalog, fakeExtra{source: pb.Source_SOURCE_WIKIPEDIA, err: errors.New("down")}).GetLabel(t.Context(), artistID)
	if err != nil || label.GetName() != "Sub Pop" || !slices.Equal(label.GetUnavailableSources(), []pb.Source{pb.Source_SOURCE_WIKIPEDIA}) {
		t.Errorf("label without Wikipedia = %v, %v", label, err)
	}
}

func TestFailedExtraIsReportedAndOthersAreKept(t *testing.T) {
	s := NewService(&fakeCatalog{},
		fakeExtra{source: pb.Source_SOURCE_LISTENBRAINZ},
		fakeExtra{source: pb.Source_SOURCE_WIKIPEDIA, err: errors.New("down")})
	artist, err := s.GetArtist(context.Background(), artistID)
	if err != nil {
		t.Fatal(err)
	}
	if artist.Name != "Radiohead" || artist.ListeningStats.GetListenCount() != 5 {
		t.Fatalf("artist = %v", artist)
	}
	if len(artist.UnavailableSources) != 1 || artist.UnavailableSources[0] != pb.Source_SOURCE_WIKIPEDIA {
		t.Fatalf("unavailable = %v", artist.UnavailableSources)
	}
}

func TestPanickingExtrasAreReportedAndTheArtistIsKept(t *testing.T) {
	artist, err := NewService(&fakeCatalog{}, ListenBrainz{}, brokenExtra{}).GetArtist(t.Context(), artistID)
	if err != nil {
		t.Fatal(err)
	}
	want := []pb.Source{pb.Source_SOURCE_LISTENBRAINZ, pb.Source_SOURCE_WIKIPEDIA}
	if artist.GetName() != "Radiohead" || !slices.Equal(artist.GetUnavailableSources(), want) {
		t.Errorf("artist = %v", artist)
	}
}

func TestPanicWhileChoosingTheEditionFailsTheRelease(t *testing.T) {
	_, err := NewService(&brokenEditionCatalog{}).GetRelease(t.Context(), releaseID, recordingID)
	if status.Code(err) != codes.Internal {
		t.Errorf("err = %v", err)
	}
}

func TestPanicWhileCollectingExtrasFailsTheRelease(t *testing.T) {
	withoutSource := struct{ Extra }{}
	_, err := NewService(&fakeCatalog{}, withoutSource).GetRelease(t.Context(), releaseID, "")
	if status.Code(err) != codes.Internal {
		t.Errorf("err = %v", err)
	}
}

func TestCatalogFailureFailsTheRequest(t *testing.T) {
	s := NewService(&fakeCatalog{err: httpx.ErrNotFound})
	if _, err := s.GetRelease(context.Background(), releaseID, ""); !errors.Is(err, httpx.ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestInvalidIDIsRejected(t *testing.T) {
	s := NewService(&fakeCatalog{})
	for _, id := range []string{"", "radiohead", releaseID + "/x", "../artist"} {
		if _, err := s.GetRelease(context.Background(), id, ""); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: err = %v", id, err)
		}
	}
}

func TestLabelNamesItsCurrentOwnersOnce(t *testing.T) {
	relation := func(kind, direction, id string, ended bool) musicbrainz.Relation {
		return musicbrainz.Relation{Type: kind, Direction: direction, Ended: ended, Label: &musicbrainz.Label{ID: id, Name: "Label " + id}}
	}
	site := musicbrainz.Relation{Type: "official site", Direction: "forward"}
	site.URL.Resource = "https://example.com"
	s := NewService(&fakeCatalog{label: musicbrainz.Label{
		ID: artistID, Name: "Republic Records", Country: "US", LifeSpan: musicbrainz.LifeSpan{Begin: "1994-08-02"},
		Relations: []musicbrainz.Relation{
			relation("label ownership", "backward", "former", true), relation("label ownership", "forward", "owned", false),
			relation("label distribution", "backward", "distributor", false), relation("label ownership", "backward", "first", false),
			relation("label ownership", "backward", "first", false), relation("label ownership", "backward", "second", false), site,
		},
	}})
	got, err := s.GetLabel(t.Context(), artistID)
	if err != nil {
		t.Fatal(err)
	}
	want := &pb.LabelDetails{
		Id: artistID, Name: "Republic Records", Country: "US", BeginDate: &date.Date{Year: 1994, Month: 8, Day: 2},
		Links:   []*pb.Link{{Type: "official site", Url: "https://example.com"}},
		Parents: []*pb.LabelRef{{Id: "first", Name: "Label first"}, {Id: "second", Name: "Label second"}},
	}
	if !proto.Equal(got, want) {
		t.Errorf("label = %v, want %v", got, want)
	}
	if _, err := s.GetLabel(t.Context(), "republic"); !errors.Is(err, ErrInvalid) {
		t.Errorf("err = %v", err)
	}
}

func TestListEditions(t *testing.T) {
	cd, dvd, unknown := musicbrainz.Medium{Format: "CD", TrackCount: 12}, musicbrainz.Medium{Format: "DVD", TrackCount: 5}, musicbrainz.Medium{TrackCount: 1}
	catalog := &fakeCatalog{group: musicbrainz.ReleaseGroup{Releases: []musicbrainz.Release{
		{ID: "bootleg", Status: "Bootleg", Date: "1990", Media: []musicbrainz.Medium{unknown}},
		{ID: "undated", Status: "Official"},
		{ID: "deluxe", Title: "OK Computer", Disambiguation: "deluxe", Status: "Official", Date: "2009-03", Country: "GB", Media: []musicbrainz.Medium{cd, dvd, cd, unknown}},
		{ID: "b", Status: "Official", Date: "1997-05-21"},
		{ID: "a", Status: "Official", Date: "1997-05-21", Media: []musicbrainz.Medium{cd}},
	}}}
	s := NewService(catalog)
	editions, err := s.ListEditions(t.Context(), releaseID)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, edition := range editions {
		ids = append(ids, edition.Id)
	}
	if !slices.Equal(ids, []string{"a", "b", "deluxe", "undated", "bootleg"}) {
		t.Fatalf("editions = %v", ids)
	}
	if deluxe := editions[2]; deluxe.Title != "OK Computer" || deluxe.Disambiguation != "deluxe" || deluxe.Date.GetYear() != 2009 || deluxe.Date.GetMonth() != 3 ||
		deluxe.Country != "GB" || deluxe.Status != "Official" || deluxe.Format != "2×CD + DVD" || deluxe.TrackCount != 30 {
		t.Errorf("deluxe = %v", deluxe)
	}
	if editions[0].Format != "CD" || editions[3].Date != nil || editions[4].Format != "" || editions[4].TrackCount != 1 {
		t.Errorf("editions = %v", editions)
	}
	if _, err := s.ListEditions(t.Context(), "nope"); !errors.Is(err, ErrInvalid) {
		t.Errorf("bad ID: err = %v", err)
	}
	catalog.err = httpx.ErrNotFound
	if _, err := s.ListEditions(t.Context(), releaseID); !errors.Is(err, httpx.ErrNotFound) {
		t.Errorf("missing release: err = %v", err)
	}
}

func TestEditionIsEarliestOfficialWithStableTie(t *testing.T) {
	got := representative("", []musicbrainz.Release{
		{ID: "undated", Status: "Official"},
		{ID: "bootleg", Status: "Bootleg", Date: "1990"},
		{ID: "year", Status: "Official", Date: "1997"},
		{ID: "b", Status: "Official", Date: "1997-05-21"},
		{ID: "a", Status: "Official", Date: "1997-05-21"},
	})
	if got.ID != "a" {
		t.Fatalf("edition = %s", got.ID)
	}
}

func TestEditionHasTheReleasesOwnTitle(t *testing.T) {
	japanese := musicbrainz.Release{ID: "japanese", Title: "アメリカで最低の男", Status: "Official", Date: "2026-12-16"}
	original := musicbrainz.Release{ID: "original", Title: "Wor$t Man in America", Status: "Official", Date: "2027-02"}
	bootleg := musicbrainz.Release{ID: "bootleg", Title: "wor$t man in america", Status: "Bootleg", Date: "2026-01"}
	for _, test := range []struct {
		name, title string
		editions    []musicbrainz.Release
		want        string
	}{
		{"a translated pressing came first", "wor$t man in america", []musicbrainz.Release{japanese, bootleg, original}, "original"},
		{"the release itself is Japanese", "アメリカで最低の男", []musicbrainz.Release{original, japanese}, "japanese"},
		{"no official pressing has the title", "Another Title", []musicbrainz.Release{original, bootleg, japanese}, "japanese"},
	} {
		if got := representative(test.title, test.editions); got.ID != test.want {
			t.Errorf("%s: edition = %s, want %s", test.name, got.ID, test.want)
		}
	}
}

func TestEditionsAreBrowsedOnlyWhenLookupIsCapped(t *testing.T) {
	for _, count := range []int{1, musicbrainz.LookupReleasesCap} {
		catalog := &fakeCatalog{
			group:    musicbrainz.ReleaseGroup{ID: releaseID, Releases: make([]musicbrainz.Release, count)},
			official: []musicbrainz.Release{{ID: "browsed", Status: "Official"}},
		}
		release, err := NewService(catalog).GetRelease(context.Background(), releaseID, "")
		if err != nil {
			t.Fatal(err)
		}
		capped := count == musicbrainz.LookupReleasesCap
		if catalog.browsed != capped || (release.Edition.Id == "browsed") != capped {
			t.Errorf("count %d: browsed=%v edition=%s", count, catalog.browsed, release.Edition.Id)
		}
	}
}

func TestReleaseWithoutEditions(t *testing.T) {
	release, err := NewService(&fakeCatalog{group: musicbrainz.ReleaseGroup{ID: releaseID}}).GetRelease(context.Background(), releaseID, "")
	if err != nil || release.Edition != nil {
		t.Fatalf("release=%v err=%v", release, err)
	}
}

func TestConcurrentLookupsShareOneCallAndSurviveACancelledCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		catalog := &fakeCatalog{block: make(chan struct{})}
		s := NewService(catalog)
		first, cancel := context.WithCancel(context.Background())
		firstErr, secondErr := make(chan error, 1), make(chan error, 1)
		go func() { _, err := s.GetRelease(first, releaseID, ""); firstErr <- err }()
		synctest.Wait()
		go func() { _, err := s.GetRelease(context.Background(), releaseID, ""); secondErr <- err }()
		synctest.Wait()
		cancel()
		if err := <-firstErr; !errors.Is(err, context.Canceled) {
			t.Errorf("first err = %v", err)
		}
		close(catalog.block)
		if err := <-secondErr; err != nil {
			t.Errorf("second err = %v", err)
		}
		if n := catalog.groupLookups.Load(); n != 1 {
			t.Errorf("lookups = %d", n)
		}
	})
}

func TestInteractiveLookupDoesNotJoinABackgroundOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		catalog := &priorityCatalog{releaseBackground: make(chan struct{})}
		s := NewService(catalog)
		background := httpx.WithBackground(t.Context())
		results := make(chan error, 2)
		for range 2 {
			go func() { _, err := s.GetRelease(background, releaseID, ""); results <- err }()
		}
		synctest.Wait()
		if _, err := s.GetRelease(t.Context(), releaseID, ""); err != nil {
			t.Fatal(err)
		}
		close(catalog.releaseBackground)
		for range 2 {
			if err := <-results; err != nil {
				t.Error(err)
			}
		}
		if b, i := catalog.background.Load(), catalog.interactive.Load(); b != 1 || i != 1 {
			t.Errorf("background lookups = %d, interactive lookups = %d", b, i)
		}
	})
}

type priorityCatalog struct {
	fakeCatalog
	releaseBackground       chan struct{}
	background, interactive atomic.Int32
}

func (c *priorityCatalog) ReleaseGroup(ctx context.Context, _ string) (musicbrainz.ReleaseGroup, error) {
	if httpx.IsBackground(ctx) {
		c.background.Add(1)
		<-c.releaseBackground
	} else {
		c.interactive.Add(1)
	}
	return musicbrainz.ReleaseGroup{}, nil
}

type slowSearchCatalog struct {
	fakeCatalog
}

func (*slowSearchCatalog) SearchArtists(context.Context, string, int, int) (musicbrainz.Page[musicbrainz.Artist], error) {
	time.Sleep(time.Second)
	return musicbrainz.Page[musicbrainz.Artist]{Total: 1}, nil
}

func (*slowSearchCatalog) SearchReleaseGroups(context.Context, string, []string, int, int) (musicbrainz.Page[musicbrainz.ReleaseGroup], error) {
	time.Sleep(time.Second)
	return musicbrainz.Page[musicbrainz.ReleaseGroup]{Total: 2}, nil
}

func TestSearchLooksUpBothTypesAtTheSameTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		resp, err := NewService(&slowSearchCatalog{}).Search(t.Context(), &pb.SearchRequest{Query: "x"})
		if err != nil || resp.TotalArtists != 1 || resp.TotalReleases != 2 {
			t.Fatalf("resp = %v, err = %v", resp, err)
		}
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("search took %v", elapsed)
		}
	})
}

func TestSearchPagesUntilBothTypesAreExhausted(t *testing.T) {
	catalog := &fakeCatalog{
		artists: musicbrainz.Page[musicbrainz.Artist]{Total: 5, Items: []musicbrainz.Artist{{Name: "Radiohead", Type: "Group"}}},
		groups:  musicbrainz.Page[musicbrainz.ReleaseGroup]{Total: 15},
	}
	s := NewService(catalog)
	first, err := s.Search(context.Background(), &pb.SearchRequest{Query: "radiohead", PageSize: 10})
	if err != nil || first.NextPageToken == "" || first.Artists[0].Type != pb.ArtistType_ARTIST_TYPE_GROUP {
		t.Fatalf("first=%v err=%v", first, err)
	}
	second, err := s.Search(context.Background(), &pb.SearchRequest{Query: "radiohead", PageSize: 10, PageToken: first.NextPageToken})
	if err != nil || second.NextPageToken != "" || catalog.offset != 10 {
		t.Fatalf("second=%v err=%v offset=%d", second, err, catalog.offset)
	}
}

func TestSearchHonoursTypesAndRejectsBadInput(t *testing.T) {
	catalog := &fakeCatalog{artists: musicbrainz.Page[musicbrainz.Artist]{Total: 5}, groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Total: 9}}
	s := NewService(catalog)
	got, err := s.Search(context.Background(), &pb.SearchRequest{Query: "x", Types: []pb.EntityType{pb.EntityType_ENTITY_TYPE_RELEASE}})
	if err != nil || got.TotalArtists != 0 || got.TotalReleases != 9 {
		t.Fatalf("got=%v err=%v", got, err)
	}
	for _, req := range []*pb.SearchRequest{
		{Query: "  "}, {Query: "x", PageSize: -1}, {Query: "x", PageToken: "!"}, {Query: "x", Types: []pb.EntityType{0}}, {Query: "x", Types: []pb.EntityType{99}},
		{Query: "x", ReleaseTypes: []pb.ReleaseType{0}}, {Query: "x", ReleaseTypes: []pb.ReleaseType{99}},
		{Query: "x", Types: []pb.EntityType{pb.EntityType_ENTITY_TYPE_TRACK}, ReleaseTypes: []pb.ReleaseType{pb.ReleaseType_RELEASE_TYPE_ALBUM}},
	} {
		if _, err := s.Search(context.Background(), req); !errors.Is(err, ErrInvalid) {
			t.Errorf("%v: err = %v", req, err)
		}
	}
}

func TestSearchAsksOnlyForTheTypesItNeeds(t *testing.T) {
	artist, release, track := pb.EntityType_ENTITY_TYPE_ARTIST, pb.EntityType_ENTITY_TYPE_RELEASE, pb.EntityType_ENTITY_TYPE_TRACK
	for _, test := range []struct {
		types                     []pb.EntityType
		artists, releases, tracks int
	}{
		{nil, 1, 1, 0}, {[]pb.EntityType{artist}, 1, 0, 0}, {[]pb.EntityType{release}, 0, 1, 0},
		{[]pb.EntityType{track}, 0, 0, 1}, {[]pb.EntityType{track, release}, 0, 1, 1},
	} {
		catalog := &fakeCatalog{}
		if _, err := NewService(catalog).Search(t.Context(), &pb.SearchRequest{Query: "x", Types: test.types}); err != nil {
			t.Fatal(err)
		}
		if catalog.artistLookups != test.artists || int(catalog.groupLookups.Load()) != test.releases || catalog.trackSearches != test.tracks {
			t.Errorf("%v: %d artist, %d release and %d track searches", test.types, catalog.artistLookups, catalog.groupLookups.Load(), catalog.trackSearches)
		}
	}
}

func TestSearchPassesReleaseTypes(t *testing.T) {
	catalog := &fakeCatalog{}
	_, err := NewService(catalog).Search(t.Context(), &pb.SearchRequest{
		Query: "x", Types: []pb.EntityType{pb.EntityType_ENTITY_TYPE_RELEASE},
		ReleaseTypes: []pb.ReleaseType{pb.ReleaseType_RELEASE_TYPE_EP, pb.ReleaseType_RELEASE_TYPE_SINGLE},
	})
	if err != nil || !slices.Equal(catalog.types, []string{"ep", "single"}) {
		t.Errorf("types = %v, err = %v", catalog.types, err)
	}
}

func TestSearchReturnsTracksWithTheirMainRelease(t *testing.T) {
	on := func(id, status, date string, secondary ...string) musicbrainz.Release {
		return musicbrainz.Release{Status: status, Date: date, ReleaseGroup: musicbrainz.ReleaseGroup{ID: id, PrimaryType: "Album", SecondaryTypes: secondary}}
	}
	catalog := &fakeCatalog{totalRecordings: 12, recordings: []musicbrainz.Recording{
		{
			ID: recordingID, Title: "Airbag", FirstReleaseDate: "1997-05-21",
			ArtistCredit: []musicbrainz.ArtistCredit{{Name: "Radiohead", Artist: musicbrainz.Artist{ID: artistID}}},
			Releases: []musicbrainz.Release{
				on("bootleg", "Bootleg", "1996"), on("compilation", "Official", "1996", "Compilation"), on("reissue", "Official", "2017"), on(releaseID, "Official", "1997-06"),
			},
		},
		{ID: "unreleased", Title: "Lift"},
	}}
	s := NewService(catalog)
	tracks := []pb.EntityType{pb.EntityType_ENTITY_TYPE_TRACK}
	first, err := s.Search(t.Context(), &pb.SearchRequest{Query: "airbag", PageSize: 10, Types: tracks})
	if err != nil || first.TotalTracks != 12 || first.NextPageToken == "" || len(first.Tracks) != 2 || len(first.Releases) != 0 {
		t.Fatalf("first = %v, err = %v", first, err)
	}
	want := &pb.ReleaseMatch{RecordingId: recordingID, Release: &pb.ReleaseSummary{
		Id: releaseID, Title: "Airbag", PrimaryType: pb.ReleaseType_RELEASE_TYPE_ALBUM, FirstReleaseDate: &date.Date{Year: 1997, Month: 5, Day: 21},
		ArtistCredits: []*pb.ArtistCredit{{ArtistId: artistID, Name: "Radiohead"}}, CoverArtUrl: releaseCoverURL(releaseID),
	}}
	if !proto.Equal(first.Tracks[0], want) {
		t.Errorf("track = %v, want %v", first.Tracks[0], want)
	}
	if lone := first.Tracks[1]; lone.RecordingId != "unreleased" || lone.Release.Id != "" || lone.Release.CoverArtUrl != "" {
		t.Errorf("track without a release = %v", lone)
	}
	second, err := s.Search(t.Context(), &pb.SearchRequest{Query: "airbag", PageSize: 10, Types: tracks, PageToken: first.NextPageToken})
	if err != nil || second.NextPageToken != "" || catalog.offset != 10 {
		t.Errorf("second = %v, err = %v, offset = %d", second, err, catalog.offset)
	}
}

func TestListArtistReleasesPassesTypes(t *testing.T) {
	catalog := &fakeCatalog{groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Total: 1}}
	_, err := NewService(catalog).ListArtistReleases(context.Background(), &pb.ListArtistReleasesRequest{
		ArtistId: artistID, Types: []pb.ReleaseType{pb.ReleaseType_RELEASE_TYPE_ALBUM, pb.ReleaseType_RELEASE_TYPE_EP}})
	if err != nil || len(catalog.types) != 2 || catalog.types[1] != "ep" {
		t.Fatalf("types=%v err=%v", catalog.types, err)
	}
}

func TestPartialDate(t *testing.T) {
	for in, want := range map[string][3]int32{
		"1997-05-21": {1997, 5, 21}, "1997-05": {1997, 5, 0}, "1997": {1997, 0, 0}, "1997-??-21": {1997, 0, 0},
	} {
		got := partialDate(in)
		if [3]int32{got.GetYear(), got.GetMonth(), got.GetDay()} != want {
			t.Errorf("partialDate(%q) = %v", in, got)
		}
	}
	if partialDate("") != nil || partialDate("????-05") != nil {
		t.Error("unknown year must be nil")
	}
}

func TestRequestedEditionMustBelongToTheRelease(t *testing.T) {
	const editionID = "1834eae1-741b-3c03-9ca5-0df3decb43ea"
	group := musicbrainz.ReleaseGroup{ID: releaseID, Releases: []musicbrainz.Release{{ID: "original", Status: "Official"}}}
	release, err := NewService(&fakeCatalog{group: group}).GetRelease(context.Background(), releaseID, editionID)
	if err != nil || release.Edition.Id != editionID {
		t.Fatalf("release=%v err=%v", release, err)
	}
	other := musicbrainz.ReleaseGroup{ID: artistID}
	if _, err := NewService(&fakeCatalog{group: other}).GetRelease(context.Background(), artistID, editionID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
	if _, err := NewService(&fakeCatalog{group: group}).GetRelease(context.Background(), releaseID, "deluxe"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
}

func TestCoverIsTheRequestedEditionsOwnWhenItHasOne(t *testing.T) {
	const editionID = "1834eae1-741b-3c03-9ca5-0df3decb43ea"
	groupCover := "https://coverartarchive.org/release-group/" + releaseID + "/front-1200"
	editionCover := "https://coverartarchive.org/release/" + editionID + "/front-1200"
	for _, test := range []struct {
		name      string
		requested string
		hasFront  bool
		want      string
	}{
		{"own cover", editionID, true, editionCover},
		{"no own cover", editionID, false, groupCover},
		{"no edition requested", "", true, groupCover},
	} {
		catalog := &fakeCatalog{
			group:    musicbrainz.ReleaseGroup{ID: releaseID, Releases: []musicbrainz.Release{{ID: editionID, Status: "Official"}}},
			coverArt: musicbrainz.CoverArt{Front: test.hasFront},
		}
		release, err := NewService(catalog).GetRelease(context.Background(), releaseID, test.requested)
		if err != nil || release.CoverArtUrl != test.want {
			t.Errorf("%s: cover=%s err=%v", test.name, release.GetCoverArtUrl(), err)
		}
	}
}

func TestTrackListsEachReleaseOnceOfficialThenEarliest(t *testing.T) {
	edition := func(group, status, date string) musicbrainz.Release {
		return musicbrainz.Release{Status: status, ReleaseGroup: musicbrainz.ReleaseGroup{ID: group, FirstReleaseDate: date}}
	}
	catalog := &fakeCatalog{recording: musicbrainz.Recording{
		ID: recordingID, Title: "Airbag", Length: 284400, FirstReleaseDate: "1997-05-21",
		ArtistCredit: []musicbrainz.ArtistCredit{{Name: "Radiohead", Artist: musicbrainz.Artist{ID: artistID}}},
		Releases: []musicbrainz.Release{
			edition("bootleg", "Bootleg", "1990"),
			edition("compilation", "Official", "2008"),
			edition("album", "Promotion", "1997-05-21"),
			edition("album", "Official", "1997-05-21"),
		},
	}}
	track, err := NewService(catalog).GetTrack(context.Background(), recordingID)
	if err != nil {
		t.Fatal(err)
	}
	if track.Id != recordingID || track.Title != "Airbag" || track.Duration.AsDuration().Milliseconds() != 284400 ||
		track.ArtistCredits[0].ArtistId != artistID || track.FirstReleaseDate.GetYear() != 1997 {
		t.Errorf("track = %v", track)
	}
	var ids []string
	for _, release := range track.Releases {
		ids = append(ids, release.Id)
	}
	if !slices.Equal(ids, []string{"album", "compilation", "bootleg"}) {
		t.Errorf("releases = %v", ids)
	}
}

func TestTrackReleasesArePagedOnlyWhenLookupIsCapped(t *testing.T) {
	for _, count := range []int{1, musicbrainz.LookupReleasesCap} {
		catalog := &fakeCatalog{
			recording:   musicbrainz.Recording{ID: recordingID, Releases: make([]musicbrainz.Release, count)},
			allReleases: []musicbrainz.Release{{ReleaseGroup: musicbrainz.ReleaseGroup{ID: "paged"}}},
		}
		track, err := NewService(catalog).GetTrack(context.Background(), recordingID)
		if err != nil {
			t.Fatal(err)
		}
		capped := count == musicbrainz.LookupReleasesCap
		if (catalog.pagedRecordingID == recordingID) != capped || (track.Releases[0].Id == "paged") != capped {
			t.Errorf("count %d: paged=%q releases=%v", count, catalog.pagedRecordingID, track.Releases)
		}
	}
}

func TestTrackWithoutLengthOrReleases(t *testing.T) {
	track, err := NewService(&fakeCatalog{recording: musicbrainz.Recording{ID: recordingID}}).GetTrack(context.Background(), recordingID)
	if err != nil || track.Duration != nil || len(track.Releases) != 0 {
		t.Fatalf("track=%v err=%v", track, err)
	}
}

func TestTrackLookupErrors(t *testing.T) {
	if _, err := NewService(&fakeCatalog{}).GetTrack(context.Background(), "airbag"); !errors.Is(err, ErrInvalid) {
		t.Errorf("err = %v", err)
	}
	if _, err := NewService(&fakeCatalog{err: httpx.ErrNotFound}).GetTrack(context.Background(), recordingID); !errors.Is(err, httpx.ErrNotFound) {
		t.Errorf("err = %v", err)
	}
}
