package metadata

import (
	"testing"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"
	"google.golang.org/genproto/googleapis/type/date"

	"github.com/SSinghNet/music-metadata/internal/musicbrainz"
)

func TestTitlesWithOtherNumbersDoNotMatch(t *testing.T) {
	for _, c := range []struct {
		name, wanted, found string
		want                bool
	}{
		{"next Roman numeral", "Northern Harbor III", "Northern Harbor II", false},
		{"single Roman numeral", "Northern Harbor VI", "Northern Harbor V", false},
		{"later volume", "Northern Harbor IV", "Northern Harbor III", false},
		{"sequel of an unnumbered album", "Songs From the Northern Harbor II", "Songs From the Northern Harbor", false},
		{"unnumbered album before its sequel", "Songs From the Northern Harbor", "Songs From the Northern Harbor II", false},
		{"numeral before a subtitle", "Harbor II: Northern Lights and Songs", "Harbor: Northern Lights and Songs", false},
		{"number word after volume", "The Complete Northern Recordings, Volume Two", "The Complete Northern Recordings, Volume One", false},
		{"number word in brackets", "Northern Harbor Songs (Harbor Volume Three)", "Northern Harbor Songs (Harbor Volume Two)", false},
		{"numeral after part", "Selected Northern Works, Part II", "Selected Northern Works, Part I", false},
		{"number word at the end", "Songs From the Northern Harbor Two", "Songs From the Northern Harbor One", false},
		{"number word before edition words", "Songs From the Northern Harbor Two (Deluxe)", "Songs From the Northern Harbor One (Deluxe)", false},
		{"single numeral before edition words", "Songs From the Northern Harbor X Deluxe", "Songs From the Northern Harbor V Deluxe", false},
		{"numeral alone", "X", "10", false},
		{"no one and number one", "No One", "No. 1", false},
		{"number words after no", "Songs From the Northern Harbor No. Two", "Songs From the Northern Harbor No. One", false},
		{"letter after side", "Northern Kaleidoscope Side B", "Northern Kaleidoscope Side A", false},
		{"number one and no number", "Songs From the Northern Harbor No. One", "Songs From the Northern Harbor", false},
		{"no number and number one", "Songs From the Northern Harbor", "Songs From the Northern Harbor No. One", false},
		{"volume in brackets with an edition word", "Northern Harbor (Vol. 1 EP)", "Northern Harbor (Vol. 2 EP)", false},
		{"volume words in brackets with an edition word", "Northern Harbor (Volume Two Deluxe Edition)", "Northern Harbor (Volume One Deluxe Edition)", false},
		{"volume in brackets that only one title has", "Northern Harbor (Vol. 1 EP)", "Northern Harbor", false},
		{"volume in brackets that only the other title has", "Northern Harbor", "Northern Harbor (Vol. 1 EP)", false},

		{"volume with and without brackets", "Northern Harbor (Vol. 1 EP)", "Northern Harbor Vol. 1 EP", true},
		{"volume without and with brackets", "Northern Harbor Vol. 1 EP", "Northern Harbor (Vol. 1 EP)", true},
		{"part in brackets and after a comma", "Northern Harbor (Part Two EP)", "Northern Harbor, Part Two EP", true},
		{"remaster in brackets and after a dash", "Harbor (2011 Remaster)", "Harbor - 2011 Remaster", true},
		{"edition with and without brackets", "Northern Harbor (1999 Edition)", "Northern Harbor 1999 Edition", true},
		{"anniversary after a colon and in brackets", "Northern Harbor: 20th Anniversary Super Deluxe", "Northern Harbor (20th Anniversary Super Deluxe)", true},
		{"guest with and without brackets", "Northern Harbor (with 2 Chainz)", "Northern Harbor with 2 Chainz", true},
		{"brackets and an article", "The Northern Harbor (Vol. 1 EP)", "Northern Harbor Vol. 1 EP", true},
		{"no one", "No One", "No One", true},
		{"no one with a full stop", "Songs for No One", "Songs for No. One", true},
		{"number one and digit", "Northern Harbor No. One", "Northern Harbor No. 1", true},
		{"the same volume, other edition words", "Northern Harbor (Vol. 1 EP)", "Northern Harbor (Volume One, Deluxe Edition)", true},
		{"guest whose name looks like a number", "Sativa (feat. No I.D.)", "Sativa", true},
		{"guest whose name looks like an act", "Northern Harbor (ft. Act II)", "Northern Harbor", true},
		{"guest whose name looks like a side", "Northern Harbor", "Northern Harbor (with Side A)", true},
		{"anniversary that only one title has", "Northern Harbor (10th Anniversary Edition)", "Northern Harbor", true},
		{"two anniversaries", "Northern Harbor (10th Anniversary Edition)", "Northern Harbor (20th Anniversary Edition)", true},
		{"numeral and digit", "Northern Harbor II", "Northern Harbor 2", true},
		{"number word and digit", "Northern Harbor, Volume One", "Northern Harbor, Vol. 1", true},
		{"number word and numeral", "Northern Harbor (Part Two)", "Northern Harbor, Part II", true},
		{"numeral and edition words", "Northern Harbor V (Deluxe Edition)", "Northern Harbor V", true},
		{"number word inside a title", "One Northern Harbor", "The One Northern Harbor", true},
		{"only a number word after an article", "The One", "One", true},
		{"pronoun", "You & I", "You and I", true},
		{"misspelled word that is no number", "Mix of Northern Harbors", "Mix of Northern Harbor", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{{Title: c.found, FirstReleaseDate: "1999", ArtistCredit: credit("Ana")}},
				&pb.MatchReleaseRequest{Title: c.wanted, Artists: []string{"Ana"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			if (resp.Match != nil) != c.want {
				t.Errorf("resp = %v", resp)
			}
		})
	}
}

func TestNumberWrittenAnotherWayIsNoEditionNote(t *testing.T) {
	for wanted, found := range map[string]string{
		"Northern Harbor (Part Two)":            "Northern Harbor, Part II",
		"Northern Harbor (Take One) (Sketches)": "Northern Harbor (Take One) (Sketches)",
	} {
		if note := missingNote(wanted, found); note != "" {
			t.Errorf("%q and %q: note = %q", wanted, found, note)
		}
	}
}

func TestArtistNamesKeepTheirNumberWords(t *testing.T) {
	for name, want := range map[string]bool{"Harbor Two": true, "Harbor 2": false} {
		got := artistSimilarity([]wantedArtist{{name: "Harbor Two"}}, credit(name), false)
		if (got == 1) != want {
			t.Errorf("%s: similarity = %v", name, got)
		}
	}
}

func TestAnotherVersionDoesNotMatchAtAnyLength(t *testing.T) {
	const long = "A Long Walk Through the Northern Harbor"
	for _, c := range []struct {
		name, wanted, found, released string
		secondary                     []string
		want                          bool
	}{
		{"live", long + " (Live)", long, "1999", nil, false},
		{"demos", long + " (Demos)", long, "1999", nil, false},
		{"remixes", long + " [Remixes]", long, "1999", nil, false},
		{"acoustic", long + " (Acoustic)", long, "1999", nil, false},
		{"instrumentals", long + " (Instrumentals)", long, "1999", nil, false},
		{"sped up", long + " (Sped Up)", long, "1999", nil, false},
		{"slowed", long + " (Slowed)", long, "1999", nil, false},
		{"live after a dash", long + " - Live", long, "1999", nil, false},
		{"live after a colon", long + ": Live", long, "1999", nil, false},
		{"live and remastered", long + " (Live, Remastered)", long, "1999", nil, false},
		{"remix EP", long + " (Remixes EP)", long, "1999", nil, false},
		{"live album of a title with that word", "Live Through the Northern Harbor (Live)", "Live Through the Northern Harbor", "1999", nil, false},
		{"another version of both", long + " (Live)", long + " (Demo)", "1999", nil, false},
		{"found live album", long, long + " (Live)", "1999", []string{"Live"}, false},
		{"found remixes", long, long + " (Remixes)", "1999", []string{"Remix"}, false},
		{"found acoustic album of the same month", "Harbor", "Harbor (Acoustic)", "2026-12-01", nil, false},

		{"live edition with demos", long + " (Live Edition with Demos)", long, "1999", nil, false},
		{"remastered with live vocals", long + " (Remastered with Live Vocals)", long, "1999", nil, false},
		{"edition with live tracks", long + " (Live)", long + " (Legacy Edition with Live Tracks)", "1999", nil, false},
		{"remaster with demos found", long + " (Demos)", long + " (Remastered + Demos)", "1999", nil, false},
		{"live album found for an edition with live tracks", long + " (Legacy Edition with Live Tracks)", long + " (Live)", "1999", []string{"Live"}, false},
		{"the same edition with live tracks", long + " (Legacy Edition with Live Tracks)", long + " (Legacy Edition with Live Tracks)", "1999", nil, true},
		{"live by type", long + " (Live)", long, "1999", []string{"Live"}, true},
		{"live without brackets", long + " (Live)", long + " Live", "1999", nil, true},
		{"found live without brackets", long + " Live", long + " (Live)", "1999", []string{"Live"}, true},
		{"singular and plural", long + " (Demos)", long + " (Demo)", "1999", nil, true},
		{"original mix", long + " (Original Mix)", long + " (Original)", "1999", nil, true},
		{"remastered", long + " (2011 Remastered)", long, "1999", nil, true},
		{"deluxe version", long + " (Deluxe Version)", long, "1999", nil, true},
		{"deluxe edition with demos", long + " (Deluxe Edition, Demos and Outtakes)", long, "1999", nil, true},
		{"other edition with live tracks", "Harbor (Legacy Edition with Live Tracks)", "Harbor", "1999", nil, true},
		{"remaster with demos", "Harbor (Remastered + Demos)", "Harbor", "1999", nil, true},
		{"deluxe edition with demos after a colon", "Harbor", "Harbor: Deluxe Edition, Demos and Outtakes", "2026-12-01", nil, true},
		{"deluxe edition with demos after a dash", "Harbor", "Harbor - Deluxe Edition, Demos and Outtakes", "2026-12-01", nil, true},
		{"word that only starts like a version", long + ": Demolition", long + ": Demolitions", "1999", nil, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp := matchAlbum(t, []musicbrainz.ReleaseGroup{{Title: c.found, FirstReleaseDate: c.released, SecondaryTypes: c.secondary, ArtistCredit: credit("Ana")}},
				&pb.MatchReleaseRequest{Title: c.wanted, Artists: []string{"Ana"}, ReferenceDate: &date.Date{Year: 2026, Month: 12, Day: 4}})
			if (resp.Match != nil) != c.want {
				t.Errorf("resp = %v", resp)
			}
		})
	}
}

func TestAnotherVersionOfATrackDoesNotMatch(t *testing.T) {
	const long = "Walking Through the Northern Harbor"
	for _, c := range []struct {
		name, wanted, found, note string
		want                      bool
	}{
		{"live", long + " (Live)", long, "", false},
		{"remix", long + " (Remix)", long, "", false},
		{"found remix", long, long + " (Remix)", "", false},
		{"found live by its note", long, long, "live, 2003-05-01: Oslo", false},
		{"live by its note", long + " (Live)", long, "live, 2003-05-01: Oslo", true},
		{"other note", long, long, "album version", true},
		{"original mix", long + " (Original Mix)", long + " (Original)", "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			catalog := &fakeCatalog{recordings: []musicbrainz.Recording{{ID: "r1", Title: c.found, Disambiguation: c.note, ArtistCredit: credit("Ana"),
				Releases: []musicbrainz.Release{{Status: "Official", Date: "1999", ReleaseGroup: musicbrainz.ReleaseGroup{ID: "rg"}}}}}}
			resp, err := NewService(catalog).MatchRelease(t.Context(), &pb.MatchReleaseRequest{
				Title: c.wanted, Artists: []string{"Ana"}, Kind: pb.ReleaseKind_RELEASE_KIND_TRACK})
			if err != nil || (resp.Match != nil) != c.want {
				t.Errorf("resp = %v, err = %v", resp, err)
			}
		})
	}
}

func TestMarksThatMakeAnotherLetterAreKept(t *testing.T) {
	for _, c := range []struct {
		wanted, found string
		want          bool
	}{
		{"사랑", "사람", false},
		{"봄날", "봄달", false},
		{"ガラス", "カラス", false},
		{"バラ", "ハラ", false},
		{"パリ", "バリ", false},
		{"パリ", "ハリ", false},
		{"사랑", "\u1109\u1161\u1105\u1161\u11bc", true},
		{"ガラス", "ｶﾞﾗｽ", true},
		{"Björk", "Bjork", true},
		{"Ελλάδα", "Ελλαδα", true},
		{"مُحَمَّد", "محمد", true},
		{"שָׁלוֹם", "שלום", true},
	} {
		if got := titleSimilarity(c.wanted, c.found); (got == 1) != c.want || !c.want && got >= matchThreshold {
			t.Errorf("%s and %s: similarity = %v", c.wanted, c.found, got)
		}
	}
}
