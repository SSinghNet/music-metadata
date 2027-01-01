package metadata

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"
	"golang.org/x/text/unicode/norm"
	"google.golang.org/genproto/googleapis/type/date"

	"github.com/SSinghNet/music-metadata/internal/musicbrainz"
)

const (
	matchThreshold      = 0.8
	maxCandidates       = 5
	maxArtistLookups    = 5
	manyArtistIDs       = 25
	maxArtistIDs        = 100
	decoratedTitleScore = 0.95
	differentNumberCap  = 0.5
	otherVersionCap     = 0.5
	singleForAlbumScore = 0.7
	extendedNameScore   = 0.85
	doubtfulMatchScore  = matchThreshold
	sameArtistThreshold = 0.9
	unprovenArtistScore = 0.75
	minExtendedLength   = 3
	closeDateRange      = 90 * 24 * time.Hour
	sameReleaseRange    = 14 * 24 * time.Hour
	voicedMark          = '\u3099'
	semiVoicedMark      = '\u309a'
	variousArtists      = "Various Artists"
	seriesNumber        = `(\d{1,3}|[ivx]+|one|two|three|four|five)`
	monthName           = `\b(jan(uary)?|feb(ruary)?|mar(ch)?|apr(il)?|may|june?|july?|aug(ust)?|sept?(ember)?|oct(ober)?|nov(ember)?|dec(ember)?)\b\.?`
)

var (
	bracketed   = regexp.MustCompile(`(?i)\s*[(\[][^)\]]*\b(feat|ft|featuring|with|deluxe|remaster|remastered|expanded|anniversary|edition|explicit|bonus|ep)\b[^)\]]*[)\]]`)
	trailing    = regexp.MustCompile(`(?i)\s+(ep|((super|digital)\s+)?deluxe(\s+(edition|version))?|(\d+(st|nd|rd|th)?[\s-]+(years?\s+)?)?anniversary(\s+deluxe)?(\s+(edition|version))?|(expanded|special|remastered)\s+edition|(feat\.?|ft\.?|featuring)\s.*)$`)
	selfTitled  = regexp.MustCompile(`(?i)^(self[\s-]?titled|s\s*/\s*t)(\s*[(\[].*)?$`)
	soundtrack  = regexp.MustCompile(`(?i)\b((original|official|motion|picture|film|movie|series|television|tv|video|game)\s+)*(soundtrack|ost)\b`)
	score       = regexp.MustCompile(`(?i)\b((original|official|motion|picture|film|movie|series|television|tv|video|game)\s+)+score\b`)
	versioned   = regexp.MustCompile(`(?i)[(\[][^)\]]*(\d|\b(live|remix\w*|mix\w*|flips?|rework\w*|demos?|instrumentals?|acoustic|unplugged|session|sped|slowed|chopped|dub|versions?|covers?|vol|volume|pt|part|disc|side|act|[ivx]+)\b)[^)\]]*[)\]]`)
	filmWording = regexp.MustCompile(`\b((music|songs|selections)\s+)?((from|and|inspired|by|the)\s+)*(soundtrack|score)\b`)
	anyBracket  = regexp.MustCompile(`\s*[(\[][^)\]]*[)\]]`)
	various     = regexp.MustCompile(`(?i)^(v\s*[/.]\s*a\.?|va|various(\s+artists?)?)$`)
	otherNotes  = regexp.MustCompile(`(?i)^(ep|explicit|lp\s*(\d+|[ivx]+)|((feat|ft)\.?|featuring|with)\s.*)$`)
	albumNumber = regexp.MustCompile(`(?i)\s*[(\[]lp\s*(\d+|[ivx]+)[)\]]`)
	afterName   = regexp.MustCompile(`\s*[(\[:]|\s+[-–—]\s+`)
	releaseDate = regexp.MustCompile(`(?i)\d{1,4}[-./]\d{1,2}[-./]\d{1,4}|\d{4}\s*[-–/]\s*\d{2}(\d{2})?\b|['’]\d{2}\b|\b\d{1,2}(st|nd|rd|th)?\s+(of\s+)?` + monthName + `|` + monthName + `\s+\d{1,2}(st|nd|rd|th)?\b`)
	oneOfSeries = regexp.MustCompile(`(?i)^\W*` + seriesNumber + `\b|#\s*\d|\b(live|nights?|days?|sets?|shows?)\W+` + seriesNumber + `\b|\b` + seriesNumber + `\W*$|\b(\d+(st|nd|rd|th)|first|second|third|fourth|fifth)\W+(night|day|set|show)\b|\b(vol|volumes?|pts?|parts?|dis[ck]s?|cd|sides?|acts?|books?|chapters?|episodes?|remix\w*|mix\w*|demos?|instrumentals?)\b`)
	editionNote = regexp.MustCompile(`(?i)\b(deluxe|remaster|remastered|expanded|anniversary|edition|bonus)\b`)
	genericNote = map[string]bool{"a": true, "an": true, "the": true, "edition": true, "version": true}
	variants    = []string{"Live", "Remix", "DJ-mix", "Demo"}
	connectors  = map[string]bool{"and": true, "feat": true, "ft": true, "featuring": true, "with": true, "x": true}
	articles    = map[string]bool{"a": true, "an": true, "the": true}
	bandArticle = map[string]bool{"the": true}
	guestNote   = regexp.MustCompile(`(?i)^\s*[(\[]\s*(feat|ft|featuring|with)\b`)
	joiners     = []string{"", "vs", "y"}
	strokes     = strings.NewReplacer("ø", "o", "ł", "l", "đ", "d", "ð", "d", "þ", "th", "ı", "i", "æ", "ae", "œ", "oe", "ß", "ss")
	numberOne   = regexp.MustCompile(`(?i)\bno\.\s*one\b`)
)

var (
	addedTracks = regexp.MustCompile(`(?i)\b(edition|remaster|remastered)\s*(?:\+|\b(?:with|plus)\b)\s*(?:demos|remixes|instrumentals|(?:live|demo|acoustic|instrumental|remix)\s+(?:tracks|songs|recordings|versions))\b`)
	extraTracks = regexp.MustCompile(`(?i)\b(deluxe|special|expanded|anniversary|bonus)\b`)
	afterMain   = regexp.MustCompile(`:\s|\s[-–—]\s`)
	versions    = map[string]*regexp.Regexp{
		"Live":         regexp.MustCompile(`(?i)\blive\b`),
		"Remix":        regexp.MustCompile(`(?i)\bremix(es|ed)?\b`),
		"Demo":         regexp.MustCompile(`(?i)\bdemos?\b`),
		"Acoustic":     regexp.MustCompile(`(?i)\bacoustic\b`),
		"Instrumental": regexp.MustCompile(`(?i)\binstrumentals?\b`),
		"Sped up":      regexp.MustCompile(`(?i)\bsped\b`),
		"Slowed":       regexp.MustCompile(`(?i)\bslowed\b`),
	}
	romanNumeral = regexp.MustCompile(`^(x{0,3})(ix|iv|v?i{0,3})$`)
	numberWords  = []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven", "twelve"}
	seriesWords  = map[string]bool{"vol": true, "volume": true, "part": true, "pt": true, "side": true, "disc": true, "act": true, "book": true, "chapter": true, "episode": true, "no": true}
)

type candidate struct {
	group       musicbrainz.ReleaseGroup
	recordingID string
	confidence  float64
	extended    bool
	doubtful    bool
	ambiguous   bool
	unproven    bool
}

type wantedArtist struct {
	name     string
	ids      []string
	exactIDs []string
}

type wantedRelease struct {
	title     string
	selfTitle string
	artists   []wantedArtist
	reference *date.Date
	earlier   []candidate
}

func (s *Service) MatchRelease(ctx context.Context, req *pb.MatchReleaseRequest) (*pb.MatchReleaseResponse, error) {
	wanted := wantedRelease{title: strings.TrimSpace(req.GetTitle()), reference: req.GetReferenceDate()}
	for _, name := range req.GetArtists() {
		if name = strings.TrimSpace(name); name != "" {
			if various.MatchString(name) {
				name = variousArtists
			}
			wanted.artists = append(wanted.artists, wantedArtist{name: name})
		}
	}
	if wanted.title == "" || len(wanted.artists) == 0 {
		return nil, invalid("title and at least one artist are required")
	}
	if groups := selfTitled.FindStringSubmatch(wanted.title); groups != nil {
		wanted.selfTitle = wanted.artists[0].name + groups[2]
	}

	var find func(context.Context, wantedRelease) ([]candidate, error)
	switch req.GetKind() {
	case pb.ReleaseKind_RELEASE_KIND_ALBUM:
		find = s.albumCandidates
	case pb.ReleaseKind_RELEASE_KIND_TRACK:
		find = s.trackCandidates
	default:
		return nil, invalid("kind must be album or track")
	}

	candidates, err := find(ctx, wanted)
	if err != nil {
		return nil, err
	}
	if (!matched(candidates) || candidates[0].doubtful) && !lacksOnlyProof(candidates) {
		for i := range candidates {
			candidates[i].ambiguous = candidates[i].ambiguous || candidates[i].doubtful
		}
		resolved, err := s.resolveArtists(ctx, wanted)
		if err != nil {
			return nil, err
		}
		resolved.earlier = candidates
		if len(resolved.artistIDs()) > 0 {
			byID, err := find(ctx, resolved)
			if err != nil {
				return nil, err
			}
			if len(byID) > 0 && (len(candidates) == 0 || candidates[0].doubtful || byID[0].confidence > candidates[0].confidence) {
				candidates = byID
			}
		}
	}
	candidates = candidates[:min(len(candidates), maxCandidates)]
	if req.GetKind() == pb.ReleaseKind_RELEASE_KIND_TRACK {
		if err := s.fillReleaseGroups(ctx, candidates); err != nil {
			return nil, err
		}
	}

	resp := &pb.MatchReleaseResponse{}
	for _, c := range candidates {
		resp.Candidates = append(resp.Candidates, &pb.ReleaseMatch{
			Release:     releaseSummary(c.group),
			Confidence:  c.confidence,
			RecordingId: c.recordingID,
		})
	}
	if !matched(candidates) {
		return resp, nil
	}
	resp.Match = resp.Candidates[0]
	if req.GetKind() != pb.ReleaseKind_RELEASE_KIND_ALBUM {
		return resp, nil
	}
	chosen, note, editionID, err := s.requestedEdition(ctx, wanted, candidates)
	if err != nil {
		return nil, err
	}
	resp.Match = resp.Candidates[chosen]
	resp.Match.EditionNote, resp.Match.EditionId = note, editionID
	resp.Candidates = slices.Insert(slices.Delete(resp.Candidates, chosen, chosen+1), 0, resp.Match)
	return resp, nil
}

func (s *Service) requestedEdition(ctx context.Context, wanted wantedRelease, candidates []candidate) (chosen int, note, editionID string, err error) {
	first := candidates[0]
	note = missingNote(wanted.title, first.group.Title)
	closest := distance(first.group.FirstReleaseDate, wanted.reference)
	for i, c := range candidates {
		candidateNote := missingNote(wanted.title, c.group.Title)
		if c.confidence != first.confidence || len(c.group.SecondaryTypes) != len(first.group.SecondaryTypes) || candidateNote == "" {
			continue
		}
		editions, err := s.catalog.FindEditions(ctx, c.group.ID, candidateNote)
		if err != nil {
			return 0, "", "", err
		}
		edition, found := chooseEdition(editions, candidateNote, wanted.reference)
		if !found {
			continue
		}
		away := distance(edition.Date, wanted.reference)
		if i == 0 || away < closest || (editionID == "" && away == closest) {
			chosen, note, editionID = i, candidateNote, edition.ID
			closest = min(closest, away)
		}
	}
	return chosen, note, editionID, nil
}

func missingNote(wanted, found string) string {
	lacks := func(found, note string) bool {
		present := strings.Fields(withoutArticles(found))
		return slices.ContainsFunc(strings.Fields(withoutArticles(note)), func(w string) bool { return !slices.Contains(present, w) })
	}
	missing := func(note string) bool {
		if !strings.ContainsFunc(note, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
			return false
		}
		return lacks(found, note) && lacks(withDigits(found), withDigits(note))
	}
	for _, bracket := range anyBracket.FindAllString(wanted, -1) {
		note := strings.Trim(strings.TrimSpace(bracket), "()[]")
		if !otherNotes.MatchString(note) && !soundtrack.MatchString(note) && missing(note) {
			return note
		}
	}
	if note := strings.TrimSpace(trailing.FindString(wanted)); editionNote.MatchString(note) && missing(note) {
		return note
	}
	return ""
}

func chooseEdition(editions []musicbrainz.Release, note string, reference *date.Date) (musicbrainz.Release, bool) {
	required := strings.Fields(withoutWords(note, genericNote))
	var fitting []musicbrainz.Release
	extra := func(r musicbrainz.Release) int {
		return len(strings.Fields(withoutWords(r.Title+" "+r.Disambiguation, genericNote)))
	}
	for _, r := range editions {
		words := strings.Fields(normalize(r.Title + " " + r.Disambiguation))
		fits := !slices.ContainsFunc(required, func(w string) bool { return !slices.Contains(words, w) })
		if r.Status == "Official" && fits {
			fitting = append(fitting, r)
		}
	}
	if len(fitting) == 0 {
		return musicbrainz.Release{}, false
	}
	return slices.MinFunc(fitting, func(a, b musicbrainz.Release) int {
		return cmp.Or(
			cmp.Compare(extra(a), extra(b)),
			cmp.Compare(distance(a.Date, reference), distance(b.Date, reference)),
			cmp.Compare(a.ID, b.ID),
		)
	}), true
}

func matched(candidates []candidate) bool {
	if len(candidates) == 0 || candidates[0].confidence < matchThreshold {
		return false
	}
	ambiguous := candidates[0].ambiguous || len(candidates) > 1 && candidates[0].extended && candidates[1].extended &&
		candidates[0].confidence == candidates[1].confidence
	return !ambiguous
}

func lacksOnlyProof(candidates []candidate) bool {
	return len(candidates) > 0 && candidates[0].confidence < matchThreshold &&
		slices.ContainsFunc(candidates, func(c candidate) bool { return c.unproven })
}

func (s *Service) resolveArtists(ctx context.Context, wanted wantedRelease) (wantedRelease, error) {
	resolved := wanted
	resolved.artists = slices.Clone(wanted.artists)
	for i, artist := range resolved.artists[:min(len(resolved.artists), maxArtistLookups)] {
		if artist.name == variousArtists {
			continue
		}
		found, err := s.catalog.FindArtists(ctx, withoutBrackets(artist.name))
		if err != nil {
			return wanted, err
		}
		for _, f := range found {
			similarity := artist.similarity(musicbrainz.ArtistCredit{Artist: f}, false)
			if similarity >= sameArtistThreshold {
				resolved.artists[i].ids = append(resolved.artists[i].ids, f.ID)
			}
			if similarity == 1 {
				resolved.artists[i].exactIDs = append(resolved.artists[i].exactIDs, f.ID)
			}
		}
	}
	if len(resolved.artistIDs()) > manyArtistIDs {
		for i, artist := range resolved.artists {
			ids := artist.ids
			if len(artist.exactIDs) > 0 {
				ids = artist.exactIDs
			}
			resolved.artists[i].ids = ids[:min(len(ids), maxArtistIDs/min(len(resolved.artists), maxArtistLookups))]
		}
	}
	return resolved, nil
}

func (w wantedRelease) artistIDs() []string {
	var ids []string
	for _, a := range w.artists {
		ids = append(ids, a.ids...)
	}
	return ids
}

func (w wantedRelease) filter() musicbrainz.ArtistFilter {
	filter := musicbrainz.ArtistFilter{IDs: w.artistIDs()}
	for _, a := range w.artists {
		filter.Names = append(filter.Names, a.name)
	}
	return filter
}

func (w wantedRelease) releasedWithin(value string, limit time.Duration) bool {
	return partialDate(value).GetMonth() != 0 && distance(value, w.reference) <= limit
}

func (w wantedRelease) provesArtists(credits []musicbrainz.ArtistCredit, released string, near bool) bool {
	dated := partialDate(released).GetDay() != 0 && w.reference.GetDay() != 0
	return dated && w.releasedWithin(released, closeDateRange) || w.namesArtists(credits, near)
}

func (w wantedRelease) namesArtists(credits []musicbrainz.ArtistCredit, near bool) bool {
	unknownArtist := slices.ContainsFunc(w.artists, func(a wantedArtist) bool {
		return !slices.ContainsFunc(credits, func(c musicbrainz.ArtistCredit) bool { return a.isNamed(c, near) })
	})
	unknownCredit := slices.ContainsFunc(credits, func(c musicbrainz.ArtistCredit) bool {
		return !slices.ContainsFunc(w.artists, func(a wantedArtist) bool { return a.isNamed(c, near) })
	})
	return !unknownArtist || !unknownCredit || w.joinsArtists(credits)
}

func (w wantedRelease) joinsArtists(credits []musicbrainz.ArtistCredit) bool {
	wanted := joinedNames(w.artists)
	if letters(withoutConnectors(wanted)) == letters(withoutConnectors(creditedText(credits))) {
		return true
	}
	plain := func(name string) string { return letters(withoutWords(withoutConnectors(name), bandArticle)) }
	wanted = plain(wanted)
	starts := []string{""}
	for _, c := range credits {
		var ends []string
		for _, name := range provenNames(c) {
			for _, start := range starts {
				for _, joiner := range joiners {
					end := start + joiner + plain(name)
					if (start != "" || joiner == "") && strings.HasPrefix(wanted, end) && !slices.Contains(ends, end) {
						ends = append(ends, end)
					}
				}
			}
		}
		starts = ends
	}
	return slices.Contains(starts, wanted)
}

func (w wantedRelease) searchTitle() string {
	if w.selfTitle == "" {
		return withJoinedWords(baseTitle(w.title))
	}
	return withoutBrackets(w.title) + " " + withoutBrackets(w.selfTitle)
}

func (w wantedRelease) titleSimilarity(found string, credits []musicbrainz.ArtistCredit) float64 {
	best := titleSimilarity(w.title, found)
	if w.selfTitle != "" {
		best = max(best, titleSimilarity(w.selfTitle, found))
	}
	if prefix, rest, ok := strings.Cut(w.title, ":"); ok && credits != nil {
		credited := slices.ContainsFunc(credits, func(c musicbrainz.ArtistCredit) bool {
			return normalize(prefix) == normalize(c.Name) || normalize(prefix) == normalize(c.Artist.Name)
		})
		if credited {
			best = max(best, titleSimilarity(rest, found)*decoratedTitleScore)
		}
	}
	return best
}

func (w wantedRelease) isOtherVersion(found string, secondaryTypes []string) bool {
	return namesMissingVersion(w.title, found, secondaryTypes) || namesMissingVersion(found, w.title, nil)
}

func namesMissingVersion(title, other string, otherTypes []string) bool {
	title, other = addedTracks.ReplaceAllString(title, "$1"), addedTracks.ReplaceAllString(other, "$1")
	var notes []string
	for _, note := range anyBracket.FindAllString(title, -1) {
		if !extraTracks.MatchString(note) {
			notes = append(notes, note)
		}
	}
	main := anyBracket.ReplaceAllString(title, "")
	if at := afterMain.FindStringIndex(main); at != nil {
		if !extraTracks.MatchString(main[at[0]:]) {
			notes = append(notes, main[at[0]:])
		}
		main = main[:at[0]]
	}
	named := strings.Join(notes, " ")
	for kind, words := range versions {
		inBoth := len(words.FindAllString(other, -1)) > len(words.FindAllString(main, -1))
		if words.MatchString(named) && !inBoth && !slices.Contains(otherTypes, kind) {
			return true
		}
	}
	return false
}

func (w wantedRelease) partlyTitled(rg musicbrainz.ReleaseGroup) bool {
	if isVariant(rg) {
		return false
	}
	title := cmp.Or(w.selfTitle, w.title)
	if w.releasedWithin(rg.FirstReleaseDate, closeDateRange) && extends(title, rg.Title) {
		return true
	}
	if main, subtitle, ok := strings.Cut(title, ": "); ok && !versioned.MatchString("("+withoutWords(subtitle, nil)+")") &&
		normalize(main) == normalize(rg.Title) && w.releasedWithin(rg.FirstReleaseDate, sameReleaseRange) {
		return true
	}
	if numbered := albumNumber.ReplaceAllString(title, ""); numbered != title {
		if rg.PrimaryType != "Album" || len(rg.SecondaryTypes) > 0 {
			return false
		}
		return normalize(numbered) == normalize(rg.Title) && w.releasedWithin(rg.FirstReleaseDate, sameReleaseRange)
	}
	short := withoutBrackets(title)
	return short != title && !versioned.MatchString(title) &&
		normalize(short) == normalize(rg.Title) && w.releasedWithin(rg.FirstReleaseDate, sameReleaseRange)
}

func (w wantedRelease) isDoubtful(rg musicbrainz.ReleaseGroup) bool {
	if rg.PrimaryType != "Album" || !w.releasedWithin(rg.FirstReleaseDate, sameReleaseRange) {
		return false
	}
	var exact []wantedArtist
	for _, a := range w.artists {
		exact = append(exact, wantedArtist{name: a.name, ids: a.exactIDs})
	}
	isUnwanted := func(c musicbrainz.ArtistCredit) bool {
		return !slices.ContainsFunc(exact, func(a wantedArtist) bool { return a.similarity(c, false) == 1 })
	}
	if slices.ContainsFunc(rg.ArtistCredit, isUnwanted) {
		return false
	}
	if isVariant(rg) {
		return w.isNameOfLive(rg) && artistSimilarity(exact, rg.ArtistCredit, false) == 1
	}
	return len(exact) > 1 && exact[0].name != variousArtists && len(rg.SecondaryTypes) == 0 && normalize(w.title) == normalize(rg.Title) &&
		artistSimilarity(exact[:1], rg.ArtistCredit, false) == 1
}

func (w wantedRelease) isNameOfLive(rg musicbrainz.ReleaseGroup) bool {
	if slices.ContainsFunc(rg.SecondaryTypes, func(t string) bool { return t != "Live" && slices.Contains(variants, t) }) {
		return false
	}
	title := normalize(cmp.Or(w.selfTitle, w.title))
	return slices.ContainsFunc(afterName.FindAllStringIndex(rg.Title, -1), func(at []int) bool {
		return normalize(rg.Title[:at[0]]) == title && !oneOfSeries.MatchString(releaseDate.ReplaceAllString(rg.Title[at[0]:], " date "))
	})
}

func (w wantedRelease) castsDoubt(chosen, other musicbrainz.ReleaseGroup) bool {
	if other.ID == chosen.ID || isVariant(other) || other.PrimaryType == "Single" && !isVariant(chosen) {
		return false
	}
	title, found := plainTitle(cmp.Or(w.selfTitle, w.title)), plainTitle(other.Title)
	if !strings.HasPrefix(found+" ", title+" ") && !strings.HasPrefix(title+" ", found+" ") && similarity(title, found) < matchThreshold {
		return false
	}
	return slices.ContainsFunc(other.ArtistCredit, func(c musicbrainz.ArtistCredit) bool {
		return slices.ContainsFunc(w.artists, func(a wantedArtist) bool {
			return extends(c.Name, a.name) || a.similarity(c, true) >= matchThreshold
		})
	}) || artistSimilarity(w.artists, other.ArtistCredit, true) >= matchThreshold
}

func plainTitle(title string) string { return withoutArticles(baseTitle(withoutBrackets(title))) }

func (s *Service) albumCandidates(ctx context.Context, wanted wantedRelease) ([]candidate, error) {
	groups, err := s.catalog.FindReleaseGroups(ctx, wanted.searchTitle(), wanted.filter())
	if err != nil {
		return nil, err
	}
	var out []candidate
	for _, rg := range groups {
		near := wanted.releasedWithin(rg.FirstReleaseDate, closeDateRange)
		title := wanted.titleSimilarity(rg.Title, rg.ArtistCredit)
		otherVersion := wanted.isOtherVersion(rg.Title, rg.SecondaryTypes)
		if otherVersion {
			title = min(title, otherVersionCap)
		}
		extended := !otherVersion && title < extendedNameScore && wanted.partlyTitled(rg)
		if extended {
			title = extendedNameScore
		}
		confidence := title * artistSimilarity(wanted.artists, rg.ArtistCredit, near)
		doubtful := confidence < matchThreshold && wanted.isDoubtful(rg)
		if doubtful {
			confidence, extended = doubtfulMatchScore, true
		}
		if rg.PrimaryType == "Single" {
			confidence *= singleForAlbumScore
		}
		unproven := confidence >= matchThreshold && !wanted.provesArtists(rg.ArtistCredit, rg.FirstReleaseDate, near)
		if unproven {
			confidence = unprovenArtistScore
		}
		out = append(out, candidate{group: rg, confidence: confidence, extended: extended, doubtful: doubtful, unproven: unproven})
	}
	slices.SortStableFunc(out, func(a, b candidate) int {
		return cmp.Or(
			cmp.Compare(b.confidence, a.confidence),
			falseFirst(a.doubtful, b.doubtful),
			cmp.Compare(len(a.group.SecondaryTypes), len(b.group.SecondaryTypes)),
			cmp.Compare(distance(a.group.FirstReleaseDate, wanted.reference), distance(b.group.FirstReleaseDate, wanted.reference)),
			cmp.Compare(a.group.ID, b.group.ID),
		)
	})
	if len(out) > 0 && out[0].extended {
		out[0].ambiguous = slices.ContainsFunc(out[1:], func(c candidate) bool { return wanted.sameTitledVariant(out[0].group, c.group) })
	}
	if len(out) > 0 && out[0].doubtful {
		castsDoubt := func(c candidate) bool { return wanted.castsDoubt(out[0].group, c.group) }
		out[0].ambiguous = out[0].ambiguous || slices.ContainsFunc(out, castsDoubt) || slices.ContainsFunc(wanted.earlier, castsDoubt)
	}
	return out, nil
}

func falseFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

func (w wantedRelease) sameTitledVariant(chosen, other musicbrainz.ReleaseGroup) bool {
	return isVariant(other) && normalize(chosen.Title) == normalize(other.Title) &&
		w.releasedWithin(other.FirstReleaseDate, closeDateRange) &&
		artistSimilarity(w.artists, other.ArtistCredit, true) >= artistSimilarity(w.artists, chosen.ArtistCredit, true)
}

func (s *Service) trackCandidates(ctx context.Context, wanted wantedRelease) ([]candidate, error) {
	recordings, err := s.catalog.FindRecordings(ctx, wanted.searchTitle(), wanted.filter())
	if err != nil {
		return nil, err
	}
	var all []candidate
	for _, recording := range recordings {
		title := wanted.titleSimilarity(recording.Title, nil)
		if wanted.isOtherVersion(recording.Title+" ("+recording.Disambiguation+")", nil) {
			title = min(title, otherVersionCap)
		}
		for _, release := range recording.Releases {
			if release.Status != "Official" || release.ReleaseGroup.ID == "" {
				continue
			}
			group := release.ReleaseGroup
			group.FirstReleaseDate = release.Date
			near := wanted.releasedWithin(release.Date, closeDateRange)
			confidence := title * artistSimilarity(wanted.artists, recording.ArtistCredit, near)
			unproven := confidence >= matchThreshold &&
				!wanted.provesArtists(recording.ArtistCredit, cmp.Or(recording.FirstReleaseDate, release.Date), near)
			if unproven {
				confidence = unprovenArtistScore
			}
			all = append(all, candidate{group: group, recordingID: recording.ID, confidence: confidence, unproven: unproven})
		}
	}
	slices.SortStableFunc(all, func(a, b candidate) int {
		return cmp.Or(
			cmp.Compare(b.confidence, a.confidence),
			cmp.Compare(len(a.group.SecondaryTypes), len(b.group.SecondaryTypes)),
			cmp.Compare(sortableDate(a.group.FirstReleaseDate), sortableDate(b.group.FirstReleaseDate)),
			cmp.Compare(titleSimilarity(wanted.title, b.group.Title), titleSimilarity(wanted.title, a.group.Title)),
			cmp.Compare(a.group.ID, b.group.ID),
		)
	})

	var best []candidate
	for _, c := range all {
		repeated := slices.ContainsFunc(best, func(b candidate) bool { return b.group.ID == c.group.ID })
		if len(best) < maxCandidates && !repeated {
			best = append(best, c)
		}
	}
	return best, nil
}

func (s *Service) fillReleaseGroups(ctx context.Context, candidates []candidate) error {
	if len(candidates) == 0 {
		return nil
	}
	var ids []string
	for _, c := range candidates {
		ids = append(ids, c.group.ID)
	}
	groups, err := s.catalog.FindReleaseGroupsByID(ctx, ids)
	if err != nil {
		return err
	}
	for i := range candidates {
		for _, rg := range groups {
			if rg.ID == candidates[i].group.ID {
				candidates[i].group = rg
			}
		}
	}
	return nil
}

func isVariant(rg musicbrainz.ReleaseGroup) bool {
	return slices.ContainsFunc(rg.SecondaryTypes, func(t string) bool { return slices.Contains(variants, t) })
}

func extends(wanted, found string) bool {
	short, long := normalize(wanted), normalize(found)
	return len([]rune(short)) >= minExtendedLength && strings.HasPrefix(long, short+" ")
}

func distance(value string, reference *date.Date) time.Duration {
	released := partialDate(value)
	if reference.GetYear() == 0 || released == nil {
		return 1<<63 - 1
	}
	return midpoint(released).Sub(midpoint(reference)).Abs()
}

func midpoint(d *date.Date) time.Time {
	month, day := d.GetMonth(), cmp.Or(d.GetDay(), 15)
	if month == 0 {
		month, day = 7, 1
	}
	return time.Date(int(d.GetYear()), time.Month(month), int(day), 0, 0, 0, 0, time.UTC)
}

func titleSimilarity(wanted, found string) float64 {
	wanted, found = plainSoundtrack(wanted), plainSoundtrack(found)
	whole := wordingSimilarity(wanted, found)
	wantedFilm, wantedKind := filmMusic(wanted)
	foundFilm, foundKind := filmMusic(found)
	if wantedKind == "" || foundKind == "" {
		return whole
	}
	film := wordingSimilarity(wantedFilm, foundFilm)
	if wantedKind != foundKind {
		return min(whole, film)
	}
	return max(min(whole, film), film*decoratedTitleScore)
}

func filmMusic(title string) (film, kind string) {
	text := normalize(title)
	groups := filmWording.FindStringSubmatch(text)
	film = strings.TrimSpace(filmWording.ReplaceAllString(text, " "))
	if groups == nil || film == "" {
		return "", ""
	}
	return film, groups[len(groups)-1]
}

func withJoinedWords(title string) string {
	words := strings.Fields(normalize(title))
	if len(words) < 2 {
		return title
	}
	return title + " " + strings.Join(words, "")
}

func wordingSimilarity(wanted, found string) float64 {
	if normalize(wanted) == normalize(found) {
		return 1
	}
	otherVolume := namesMissingVolume(wanted, found) || namesMissingVolume(found, wanted)
	wantedBase, foundBase := withDigits(baseTitle(wanted)), withDigits(baseTitle(found))
	wanted, found = withDigits(wanted), withDigits(found)
	score := max(
		similarity(wanted, found),
		similarity(wantedBase, foundBase)*decoratedTitleScore,
		similarity(withoutArticles(wanted), withoutArticles(found))*decoratedTitleScore,
	)
	sameWords := withoutArticles(wanted) == withoutArticles(found)
	if !sameWords && (otherVolume || !slices.Equal(numbers(wantedBase), numbers(foundBase))) {
		return min(score, differentNumberCap)
	}
	return score
}

func namesMissingVolume(title, other string) bool {
	present := strings.Fields(withDigits(other))
	for _, note := range bracketed.FindAllString(title, -1) {
		if guestNote.MatchString(note) {
			continue
		}
		words := strings.Fields(withDigits(note))
		for i := 1; i < len(words); i++ {
			if seriesWords[words[i-1]] && slices.Equal(numbers(words[i]), words[i:i+1]) && !slices.Contains(present, words[i]) {
				return true
			}
		}
	}
	return false
}

func withDigits(title string) string {
	words := strings.Fields(normalize(numberOne.ReplaceAllString(title, "no 1")))
	named := false
	for i, word := range words {
		if word == "one" && i > 0 && words[i-1] == "no" {
			continue
		}
		inSeries := i > 0 && seriesWords[words[i-1]]
		last := named && i == len(words)-1
		named = named || !articles[word]
		number := romanValue(word)
		if len(word) < 2 && !inSeries && !last {
			number = 0
		}
		if inSeries || last {
			number = max(number, slices.Index(numberWords, word)+1)
		}
		if inSeries && len(word) == 1 {
			number = max(number, strings.Index("abcd", word)+1)
		}
		if number > 0 {
			words[i] = strconv.Itoa(number)
		}
	}
	return strings.Join(words, " ")
}

func romanValue(word string) int {
	groups := romanNumeral.FindStringSubmatch(word)
	if groups == nil {
		return 0
	}
	units := slices.Index([]string{"", "i", "ii", "iii", "iv", "v", "vi", "vii", "viii", "ix"}, groups[2])
	return 10*len(groups[1]) + units
}

func plainSoundtrack(title string) string {
	return score.ReplaceAllString(soundtrack.ReplaceAllString(title, "soundtrack"), "score")
}

func artistSimilarity(wanted []wantedArtist, credits []musicbrainz.ArtistCredit, near bool) float64 {
	var total float64
	for _, artist := range wanted {
		var best float64
		for _, c := range credits {
			best = max(best, artist.similarity(c, near))
		}
		total += best
	}
	joined := similarity(withoutConnectors(joinedNames(wanted)), withoutConnectors(creditedText(credits)))
	return max(total/float64(len(wanted)), joined)
}

func joinedNames(artists []wantedArtist) string {
	var names []string
	for _, a := range artists {
		names = append(names, a.name)
	}
	return strings.Join(names, " ")
}

func creditedText(credits []musicbrainz.ArtistCredit) string {
	var text string
	for _, c := range credits {
		text += c.Name + c.JoinPhrase
	}
	return text
}

func knownNames(credit musicbrainz.ArtistCredit) []string {
	names := []string{credit.Name, credit.Artist.Name}
	for _, alias := range credit.Artist.Aliases {
		names = append(names, alias.Name)
	}
	if last, first, ok := strings.Cut(credit.Artist.SortName, ", "); ok {
		names = append(names, first+" "+last)
	}
	return names
}

func provenNames(credit musicbrainz.ArtistCredit) []string {
	names := append(knownNames(credit), credit.Artist.SortName)
	return slices.DeleteFunc(names, func(name string) bool { return strings.TrimSpace(name) == "" })
}

func (w wantedArtist) isNamed(credit musicbrainz.ArtistCredit, near bool) bool {
	if slices.Contains(w.exactIDs, credit.Artist.ID) {
		return true
	}
	return slices.ContainsFunc(provenNames(credit), func(name string) bool {
		return letters(name) == letters(w.name) ||
			letters(name) == letters(withoutBrackets(w.name)) ||
			letters(withoutWords(name, bandArticle)) == letters(withoutWords(w.name, bandArticle)) ||
			near && extends(w.name, name)
	})
}

func (w wantedArtist) similarity(credit musicbrainz.ArtistCredit, near bool) float64 {
	if slices.Contains(w.ids, credit.Artist.ID) {
		return 1
	}
	var best float64
	for _, name := range knownNames(credit) {
		if name == "" {
			continue
		}
		best = max(best,
			similarity(normalize(w.name), normalize(name)),
			similarity(normalize(withoutBrackets(w.name)), normalize(name))*decoratedTitleScore,
			similarity(withoutWords(w.name, bandArticle), withoutWords(name, bandArticle))*decoratedTitleScore)
		if near && extends(w.name, name) {
			best = max(best, extendedNameScore)
		}
	}
	return best
}

func withoutBrackets(name string) string {
	return cmp.Or(strings.TrimSpace(anyBracket.ReplaceAllString(name, "")), name)
}

func baseTitle(title string) string {
	base := trailing.ReplaceAllString(bracketed.ReplaceAllString(title, ""), "")
	return cmp.Or(strings.TrimSpace(base), title)
}

func normalize(text string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(strokes.Replace(strings.ToLower(text))) {
		switch {
		case r == '&':
			b.WriteString(" and ")
		case unicode.IsLetter(r) || unicode.IsNumber(r) || r == voicedMark || r == semiVoicedMark:
			b.WriteRune(r)
		case r == '\'' || r == '’' || unicode.Is(unicode.Mn, r):
		default:
			b.WriteByte(' ')
		}
	}
	return cmp.Or(strings.Join(strings.Fields(norm.NFC.String(b.String())), " "), strings.ToLower(strings.TrimSpace(text)))
}

func letters(text string) string { return strings.ReplaceAll(normalize(text), " ", "") }

func withoutConnectors(text string) string { return withoutWords(text, connectors) }

func withoutArticles(text string) string { return withoutWords(text, articles) }

func withoutWords(text string, ignored map[string]bool) string {
	words := strings.Fields(normalize(text))
	kept := slices.DeleteFunc(slices.Clone(words), func(w string) bool { return ignored[w] })
	if len(kept) == 0 {
		kept = words
	}
	return strings.Join(kept, " ")
}

func similarity(a, b string) float64 {
	if a == b {
		return 1
	}
	if a == "" || b == "" {
		return 0
	}
	x, y := []rune(a), []rune(b)
	score := 1 - float64(editDistance(x, y))/float64(max(len(x), len(y)))
	if !slices.Equal(numbers(a), numbers(b)) {
		return min(score, differentNumberCap)
	}
	return score
}

func numbers(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsNumber(r) })
}

func editDistance(a, b []rune) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := range a {
		diagonal := row[0]
		row[0] = i + 1
		for j := range b {
			cost := 1
			if a[i] == b[j] {
				cost = 0
			}
			diagonal, row[j+1] = row[j+1], min(row[j+1]+1, row[j]+1, diagonal+cost)
		}
	}
	return row[len(b)]
}
