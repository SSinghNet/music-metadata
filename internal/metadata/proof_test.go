package metadata

import (
	"context"
	"testing"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"
	"google.golang.org/genproto/googleapis/type/date"

	"github.com/SSinghNet/music-metadata/internal/musicbrainz"
)

type countedSearches struct {
	*fakeCatalog
	requests int
}

func (c *countedSearches) FindReleaseGroups(ctx context.Context, title string, filter musicbrainz.ArtistFilter) ([]musicbrainz.ReleaseGroup, error) {
	c.requests++
	return c.fakeCatalog.FindReleaseGroups(ctx, title, filter)
}

func (c *countedSearches) FindArtists(ctx context.Context, name string) ([]musicbrainz.Artist, error) {
	c.requests++
	return c.fakeCatalog.FindArtists(ctx, name)
}

func aliased(name, sortName string, aliases ...string) musicbrainz.ArtistCredit {
	artist := musicbrainz.Artist{ID: "id of " + name, Name: name, SortName: sortName}
	for _, alias := range aliases {
		artist.Aliases = append(artist.Aliases, musicbrainz.Alias{Name: alias})
	}
	return musicbrainz.ArtistCredit{Name: name, Artist: artist}
}

func TestSimilarArtistNeedsProof(t *testing.T) {
	day := &date.Date{Year: 2026, Month: 12, Day: 4}
	five := []string{"Ana", "Bo", "Cleo", "Dag", "The Beaches"}
	for _, c := range []struct {
		name      string
		wanted    []string
		credits   []musicbrainz.ArtistCredit
		released  string
		reference *date.Date
		want      bool
	}{
		{"old release", []string{"The Beaches"}, credit("The Beatles"), "1999-05-01", day, false},
		{"one letter more", []string{"Anna Reyes"}, credit("Ana Reyes"), "1999-05-01", day, false},
		{"91 days apart", []string{"The Beaches"}, credit("The Beatles"), "2026-09-04", day, false},
		{"90 days apart", []string{"The Beaches"}, credit("The Beatles"), "2026-09-05", day, true},
		{"90 days later", []string{"The Beaches"}, credit("The Beatles"), "2027-03-04", day, true},
		{"release known to the month", []string{"The Beaches"}, credit("The Beatles"), "2026-12", day, false},
		{"release known to the year", []string{"The Beaches"}, credit("The Beatles"), "2026", day, false},
		{"undated release", []string{"The Beaches"}, credit("The Beatles"), "", day, false},
		{"reference known to the month", []string{"The Beaches"}, credit("The Beatles"), "2026-12-04", &date.Date{Year: 2026, Month: 12}, false},
		{"no reference", []string{"The Beaches"}, credit("The Beatles"), "2026-12-04", nil, false},

		{"alias", []string{"Jon Lindqvist"}, []musicbrainz.ArtistCredit{aliased("John Lindqvist", "Lindqvist, John", "J. L.", "Jon Lindqvist")}, "1999", nil, true},
		{"other alias", []string{"Jon Lindqvist"}, []musicbrainz.ArtistCredit{aliased("John Lindqvist", "Lindqvist, John", "Jan Lindqvist")}, "1999", nil, false},
		{"alias without the article", []string{"The Beaches"}, []musicbrainz.ArtistCredit{aliased("The Beatles", "Beatles, The", "Beaches")}, "1999", nil, true},
		{"sort name", []string{"Bo Dollar Sign"}, []musicbrainz.ArtistCredit{aliased("Bo Dollar $ign", "Bo Dollar Sign")}, "1999", nil, true},
		{"turned sort name", []string{"John Lindqvist"}, []musicbrainz.ArtistCredit{aliased("Jon Lindqvist", "Lindqvist, John")}, "1999", nil, true},
		{"credited name", []string{"Jon Lindqvist"}, []musicbrainz.ArtistCredit{{Name: "Jon Lindqvist", Artist: musicbrainz.Artist{Name: "John Lindqvist"}}}, "1999", nil, true},

		{"case, accents and punctuation", []string{"BJORK-GUDMUNDS"}, credit("Björk Gudmunds"), "1999", nil, true},
		{"no slash", []string{"ACDC"}, credit("AC/DC"), "1999", nil, true},
		{"no dash before a number", []string{"Blink182"}, credit("Blink-182"), "1999", nil, true},
		{"no dash", []string{"JayZ"}, credit("Jay-Z"), "1999", nil, true},
		{"one dash less", []string{"Wutang Clan"}, credit("Wu-Tang Clan"), "1999", nil, true},
		{"left quote", []string{"D‘Angelo"}, credit("D'Angelo"), "1999", nil, true},
		{"accent as an apostrophe", []string{"Destiny´s Child"}, credit("Destiny's Child"), "1999", nil, true},
		{"no dash in joined names", []string{"JayZ and Jon Lindqvist"}, credit("Jay-Z", "Jon Lindqvist"), "1999", nil, true},
		{"o with a stroke", []string{"Jorgen Lindqvist"}, credit("Jørgen Lindqvist"), "1999", nil, true},
		{"l with a stroke", []string{"Michal"}, credit("Michał"), "1999", nil, true},
		{"and", []string{"Harbor and Sons"}, credit("Harbor & Sons"), "1999", nil, true},
		{"article", []string{"Red Pines"}, credit("The Red Pines"), "1999", nil, true},
		{"bracketed note", []string{"Mira (Jo B. Lane)"}, credit("Mira"), "1999", nil, true},
		{"longer name, month known", []string{"Nilo"}, credit("NILO ** 4ever"), "2026-11", day, true},

		{"every artist the same", []string{"Ana", "Bo"}, credit("Bo", "Ana"), "1999", nil, true},
		{"artists joined in one name", []string{"Ana Reyes feat. The Northern Pines"}, credit("Ana Reyes", "Northern Pines"), "1999", nil, true},
		{"joined names with an alias", []string{"Ana Reyes and Jon Lindqvist"}, []musicbrainz.ArtistCredit{aliased("Ana Reyes", ""), aliased("John Lindqvist", "", "Jon Lindqvist")}, "1999", nil, true},
		{"joined with vs.", []string{"Ana Reyes vs. Jon Lindqvist"}, credit("Ana Reyes", "Jon Lindqvist"), "1999", nil, true},
		{"joined with y", []string{"Ana Reyes y Jon Lindqvist"}, credit("Ana Reyes", "Jon Lindqvist"), "1999", nil, true},
		{"joiner that is part of a name", []string{"Y La Harbor Orchestra"}, credit("La Harbor Orchestra"), "1999", nil, false},
		{"joined names, one only similar", []string{"Ana Reyes and Jon Lindqvist"}, credit("Ana Reyes", "John Lindqvist"), "1999", nil, false},
		{"joined names, one not named", []string{"The Northern Pines and Sons"}, credit("The Northern Pines", "Sons", "Bo"), "1999", nil, false},
		{"one of two only similar", []string{"Ana", "The Beaches"}, credit("Ana", "The Beatles"), "1999", nil, false},
		{"one of two only similar, close date", []string{"Ana", "The Beaches"}, credit("Ana", "The Beatles"), "2026-12-01", day, true},
		{"one of five only similar", five, credit("Ana", "Bo", "Cleo", "Dag", "The Beatles"), "1999", nil, false},
		{"one of five not credited", five, credit("Ana", "Bo", "Cleo", "Dag"), "1999", nil, true},
		{"another artist credited too", []string{"Ana"}, credit("Ana", "The Beatles"), "1999", nil, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			group := musicbrainz.ReleaseGroup{ID: "rg", Title: "Home", PrimaryType: "Album", FirstReleaseDate: c.released, ArtistCredit: c.credits}
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{group}, &pb.MatchReleaseRequest{Title: "Home", Artists: c.wanted, ReferenceDate: c.reference})
			if (resp.Match != nil) != c.want || len(resp.Candidates) != 1 {
				t.Errorf("album: resp = %v", resp)
			}

			recording := musicbrainz.Recording{ID: "r1", Title: "Home", FirstReleaseDate: c.released, ArtistCredit: c.credits,
				Releases: []musicbrainz.Release{{Status: "Official", Date: c.released, ReleaseGroup: musicbrainz.ReleaseGroup{ID: "rg"}}}}
			resp, err := NewService(&fakeCatalog{recordings: []musicbrainz.Recording{recording}}).MatchRelease(t.Context(), &pb.MatchReleaseRequest{
				Title: "Home", Artists: c.wanted, ReferenceDate: c.reference, Kind: pb.ReleaseKind_RELEASE_KIND_TRACK})
			if err != nil || (resp.Match != nil) != c.want || len(resp.Candidates) != 1 {
				t.Errorf("track: resp = %v, err = %v", resp, err)
			}
		})
	}
}

func TestReissueIsNoProofForATrack(t *testing.T) {
	recording := musicbrainz.Recording{ID: "r1", Title: "Home", FirstReleaseDate: "1969-09-26", ArtistCredit: credit("The Beatles"),
		Releases: []musicbrainz.Release{{Status: "Official", Date: "2026-12-01", ReleaseGroup: musicbrainz.ReleaseGroup{ID: "rg"}}}}
	resp, err := NewService(&fakeCatalog{recordings: []musicbrainz.Recording{recording}}).MatchRelease(t.Context(), &pb.MatchReleaseRequest{
		Title: "Home", Artists: []string{"The Beaches"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}, Kind: pb.ReleaseKind_RELEASE_KIND_TRACK})
	if err != nil || resp.Match != nil {
		t.Fatalf("resp = %v, err = %v", resp, err)
	}
}

func TestProvenArtistGoesBeforeASimilarOne(t *testing.T) {
	similar := musicbrainz.ReleaseGroup{ID: "similar", Title: "Songs From Home", FirstReleaseDate: "1999", ArtistCredit: credit("Anna Lindqvist")}
	same := musicbrainz.ReleaseGroup{ID: "same", Title: "Songs for Home", FirstReleaseDate: "1999", ArtistCredit: credit("Ana Lindqvist")}
	resp := matchAlbum(t, []musicbrainz.ReleaseGroup{similar, same}, &pb.MatchReleaseRequest{Title: "Songs From Home", Artists: []string{"Ana Lindqvist"}})
	if resp.Match.GetRelease().GetId() != "same" || len(resp.Candidates) != 2 {
		t.Fatalf("resp = %v", resp)
	}
}

func TestMissingProofCostsNoExtraRequest(t *testing.T) {
	for released, want := range map[string]bool{"1999-05-01": false, "2026-12-01": true} {
		home := musicbrainz.ReleaseGroup{Title: "Home", FirstReleaseDate: released, ArtistCredit: credit("The Beatles")}
		catalog := &countedSearches{fakeCatalog: &fakeCatalog{groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: []musicbrainz.ReleaseGroup{home}}}}
		resp, err := NewService(catalog).MatchRelease(t.Context(), &pb.MatchReleaseRequest{
			Title: "Home", Artists: []string{"The Beaches"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}, Kind: pb.ReleaseKind_RELEASE_KIND_ALBUM})
		if err != nil || (resp.Match != nil) != want || catalog.requests != 1 {
			t.Errorf("%s: resp = %v, err = %v, requests = %d", released, resp, err, catalog.requests)
		}
	}
}

func TestSimilarArtistFoundByIDNeedsProof(t *testing.T) {
	for released, want := range map[string]bool{"1999-05-01": false, "2026-12-01": true} {
		found := musicbrainz.Artist{ID: "a1", Name: "Ana Lindqvist"}
		catalog := &fakeCatalog{
			artists:          musicbrainz.Page[musicbrainz.Artist]{Items: []musicbrainz.Artist{found}},
			groupsByArtistID: []musicbrainz.ReleaseGroup{{ID: "rg", Title: "Home", FirstReleaseDate: released, ArtistCredit: []musicbrainz.ArtistCredit{{Name: "AL", Artist: found}}}},
		}
		resp, err := NewService(catalog).MatchRelease(t.Context(), &pb.MatchReleaseRequest{
			Title: "Home", Artists: []string{"Anna Lindqvist"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}, Kind: pb.ReleaseKind_RELEASE_KIND_ALBUM})
		if err != nil || (resp.Match != nil) != want {
			t.Errorf("%s: resp = %v, err = %v", released, resp, err)
		}
	}
}

func TestWeakCandidateDoesNotStopTheSearchByAlias(t *testing.T) {
	artist := musicbrainz.Artist{ID: "a1", Name: "山田花子", SortName: "Yamada, Hanako"}
	catalog := &fakeCatalog{
		groups:           musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: []musicbrainz.ReleaseGroup{{ID: "weak", Title: "Home", ArtistCredit: credit("Somebody")}}},
		artists:          musicbrainz.Page[musicbrainz.Artist]{Items: []musicbrainz.Artist{artist}},
		groupsByArtistID: []musicbrainz.ReleaseGroup{{ID: "right", Title: "Home", ArtistCredit: []musicbrainz.ArtistCredit{{Name: artist.Name, Artist: artist}}}},
	}
	resp, err := NewService(catalog).MatchRelease(t.Context(), &pb.MatchReleaseRequest{
		Title: "Home", Artists: []string{"Hanako Yamada"}, Kind: pb.ReleaseKind_RELEASE_KIND_ALBUM})
	if err != nil || resp.Match.GetRelease().GetId() != "right" {
		t.Fatalf("resp = %v, err = %v", resp, err)
	}
}
