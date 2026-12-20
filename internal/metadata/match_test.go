package metadata

import (
	"context"
	"errors"
	"testing"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"
	"google.golang.org/genproto/googleapis/type/date"

	"github.com/SSinghNet/music-metadata/internal/musicbrainz"
)

func credit(names ...string) []musicbrainz.ArtistCredit {
	var out []musicbrainz.ArtistCredit
	for i, n := range names {
		c := musicbrainz.ArtistCredit{Name: n}
		if i < len(names)-1 {
			c.JoinPhrase = " & "
		}
		out = append(out, c)
	}
	return out
}

func matchAlbum(t *testing.T, groups []musicbrainz.ReleaseGroup, req *pb.MatchReleaseRequest) *pb.MatchReleaseResponse {
	t.Helper()
	req.Kind = pb.ReleaseKind_RELEASE_KIND_ALBUM
	catalog := &fakeCatalog{groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: groups}}
	resp, err := NewService(catalog).MatchRelease(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestMatchAlbumAccepts(t *testing.T) {
	cases := []struct {
		name, title, foundTitle string
		artists, foundArtists   []string
	}{
		{"exact", "OK Computer", "OK Computer", []string{"Radiohead"}, []string{"Radiohead"}},
		{"accents and quotes", "Dont Delete the Kisses", "Don’t Delete the Kisses", []string{"Beyonce"}, []string{"Beyoncé"}},
		{"deluxe suffix", "OK Computer (Deluxe Edition)", "OK Computer", []string{"Radiohead"}, []string{"Radiohead"}},
		{"split band name", "Igor", "IGOR", []string{"Tyler", "The Creator"}, []string{"Tyler, The Creator"}},
		{"whole band name", "Igor", "IGOR", []string{"Tyler, The Creator"}, []string{"Tyler, The Creator"}},
		{"joined collaborators", "Alfredo", "Alfredo", []string{"Freddie Gibbs and The Alchemist"}, []string{"Freddie Gibbs", "The Alchemist"}},
		{"punctuation only", "!!!", "!!!", []string{"!!!"}, []string{"!!!"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{{ID: "1", Title: c.foundTitle, ArtistCredit: credit(c.foundArtists...)}},
				&pb.MatchReleaseRequest{Title: c.title, Artists: c.artists})
			if resp.Match == nil {
				t.Fatalf("no match: %v", resp.Candidates)
			}
		})
	}
}

func TestMatchAlbumRejectsButKeepsCandidates(t *testing.T) {
	cases := []struct {
		name  string
		group musicbrainz.ReleaseGroup
	}{
		{"other volume", musicbrainz.ReleaseGroup{Title: "Mixtape Vol. 2", ArtistCredit: credit("Artist")}},
		{"other artist", musicbrainz.ReleaseGroup{Title: "Mixtape Vol. 1", ArtistCredit: credit("Somebody")}},
		{"single of the same name", musicbrainz.ReleaseGroup{Title: "Mixtape Vol. 1", PrimaryType: "Single", ArtistCredit: credit("Artist")}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{c.group}, &pb.MatchReleaseRequest{Title: "Mixtape Vol. 1", Artists: []string{"Artist"}})
			if resp.Match != nil || len(resp.Candidates) != 1 {
				t.Fatalf("resp = %v", resp)
			}
		})
	}
}

func TestReferenceDateSeparatesSelfTitledAlbums(t *testing.T) {
	groups := []musicbrainz.ReleaseGroup{
		{ID: "blue", Title: "Weezer", FirstReleaseDate: "1994-05-10", ArtistCredit: credit("Weezer")},
		{ID: "black", Title: "Weezer", FirstReleaseDate: "2019-03-01", ArtistCredit: credit("Weezer")},
	}
	resp := matchAlbum(t, groups, &pb.MatchReleaseRequest{Title: "Weezer", Artists: []string{"Weezer"}, ReferenceDate: &date.Date{Year: 2019, Month: 3, Day: 4}})
	if resp.Match.GetRelease().GetId() != "black" {
		t.Fatalf("match = %v", resp.Match)
	}
}

func TestMatchTrackPrefersOriginalOfficialRelease(t *testing.T) {
	release := func(id, date, status string, secondary ...string) musicbrainz.Release {
		return musicbrainz.Release{Status: status, Date: date, ReleaseGroup: musicbrainz.ReleaseGroup{ID: id, SecondaryTypes: secondary}}
	}
	catalog := &fakeCatalog{
		recordings: []musicbrainz.Recording{
			{ID: "r1", Title: "Airbag", ArtistCredit: credit("Radiohead"), Releases: []musicbrainz.Release{
				release("bootleg", "1996", "Bootleg"),
				release("compilation", "1996", "Official", "Compilation"),
				release("ep", "1998-04-20", "Official"),
			}},
			{ID: "r2", Title: "Airbag", ArtistCredit: credit("Radiohead"), Releases: []musicbrainz.Release{release("album", "1997-05-21", "Official")}},
		},
		groups: musicbrainz.Page[musicbrainz.ReleaseGroup]{Items: []musicbrainz.ReleaseGroup{{ID: "album", Title: "OK Computer"}}},
	}
	resp, err := NewService(catalog).MatchRelease(context.Background(), &pb.MatchReleaseRequest{
		Title: "Airbag", Artists: []string{"Radiohead"}, Kind: pb.ReleaseKind_RELEASE_KIND_TRACK})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Match.GetRelease().GetTitle() != "OK Computer" || resp.Match.RecordingId != "r2" || len(resp.Candidates) != 3 {
		t.Fatalf("resp = %v", resp)
	}
}

func TestMatchWithNoResults(t *testing.T) {
	for _, kind := range []pb.ReleaseKind{pb.ReleaseKind_RELEASE_KIND_ALBUM, pb.ReleaseKind_RELEASE_KIND_TRACK} {
		resp, err := NewService(&fakeCatalog{}).MatchRelease(context.Background(), &pb.MatchReleaseRequest{Title: "x", Artists: []string{"y"}, Kind: kind})
		if err != nil || resp.Match != nil {
			t.Errorf("%v: resp=%v err=%v", kind, resp, err)
		}
	}
}

func TestMatchRejectsIncompleteRequests(t *testing.T) {
	for _, req := range []*pb.MatchReleaseRequest{
		{Artists: []string{"y"}, Kind: 1}, {Title: "x", Artists: []string{" "}, Kind: 1}, {Title: "x", Artists: []string{"y"}},
	} {
		if _, err := NewService(&fakeCatalog{}).MatchRelease(context.Background(), req); !errors.Is(err, ErrInvalid) {
			t.Errorf("%v: err = %v", req, err)
		}
	}
}
