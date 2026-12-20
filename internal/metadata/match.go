package metadata

import (
	"cmp"
	"context"
	"regexp"
	"slices"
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
	decoratedTitleScore = 0.95
	differentNumberCap  = 0.5
	singleForAlbumScore = 0.7
	extendedNameScore   = 0.85
	sameArtistThreshold = 0.9
	minExtendedLength   = 3
	closeDateRange      = 90 * 24 * time.Hour
	variousArtists      = "Various Artists"
)

var (
	bracketed  = regexp.MustCompile(`(?i)\s*[(\[][^)\]]*\b(feat|ft|featuring|with|deluxe|remaster|remastered|expanded|anniversary|edition|explicit|bonus|ep)\b[^)\]]*[)\]]`)
	trailing   = regexp.MustCompile(`(?i)\s+(ep|(feat\.?|ft\.?|featuring)\s.*)$`)
	anyBracket = regexp.MustCompile(`\s*[(\[][^)\]]*[)\]]`)
	various    = regexp.MustCompile(`(?i)^(v\s*[/.]\s*a\.?|va|various(\s+artists?)?)$`)
	variants   = []string{"Live", "Remix", "DJ-mix", "Demo"}
	connectors = map[string]bool{"and": true, "feat": true, "ft": true, "featuring": true, "with": true, "x": true}
)

type candidate struct {
	group       musicbrainz.ReleaseGroup
	recordingID string
	confidence  float64
	extended    bool
}

type wantedArtist struct {
	name string
	ids  []string
}

type wantedRelease struct {
	title     string
	artists   []wantedArtist
	reference *date.Date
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
	if !matched(candidates) {
		resolved, err := s.resolveArtists(ctx, wanted)
		if err != nil {
			return nil, err
		}
		if len(resolved.artistIDs()) > 0 {
			byID, err := find(ctx, resolved)
			if err != nil {
				return nil, err
			}
			if len(byID) > 0 && (len(candidates) == 0 || byID[0].confidence > candidates[0].confidence) {
				candidates = byID
			}
		}
	}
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
	if matched(candidates) {
		resp.Match = resp.Candidates[0]
	}
	return resp, nil
}

func matched(candidates []candidate) bool {
	if len(candidates) == 0 || candidates[0].confidence < matchThreshold {
		return false
	}
	ambiguous := len(candidates) > 1 && candidates[0].extended && candidates[1].extended &&
		candidates[0].confidence == candidates[1].confidence
	return !ambiguous
}

func (s *Service) resolveArtists(ctx context.Context, wanted wantedRelease) (wantedRelease, error) {
	resolved := wanted
	resolved.artists = slices.Clone(wanted.artists)
	for i, artist := range resolved.artists {
		if artist.name == variousArtists {
			continue
		}
		found, err := s.catalog.FindArtists(ctx, withoutBrackets(artist.name))
		if err != nil {
			return wanted, err
		}
		for _, f := range found {
			if artist.similarity(musicbrainz.ArtistCredit{Artist: f}, false) >= sameArtistThreshold {
				resolved.artists[i].ids = append(resolved.artists[i].ids, f.ID)
			}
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

func (w wantedRelease) releasedNear(value string) bool {
	return partialDate(value).GetMonth() != 0 && distance(value, w.reference) <= closeDateRange
}

func (s *Service) albumCandidates(ctx context.Context, wanted wantedRelease) ([]candidate, error) {
	groups, err := s.catalog.FindReleaseGroups(ctx, baseTitle(wanted.title), wanted.filter())
	if err != nil {
		return nil, err
	}
	var out []candidate
	for _, rg := range groups {
		near := wanted.releasedNear(rg.FirstReleaseDate)
		title := titleSimilarity(wanted.title, rg.Title)
		extended := title < extendedNameScore && near && !isVariant(rg) && extends(wanted.title, rg.Title)
		if extended {
			title = extendedNameScore
		}
		confidence := title * artistSimilarity(wanted.artists, rg.ArtistCredit, near)
		if rg.PrimaryType == "Single" {
			confidence *= singleForAlbumScore
		}
		out = append(out, candidate{group: rg, confidence: confidence, extended: extended})
	}
	slices.SortStableFunc(out, func(a, b candidate) int {
		return cmp.Or(
			cmp.Compare(b.confidence, a.confidence),
			cmp.Compare(len(a.group.SecondaryTypes), len(b.group.SecondaryTypes)),
			cmp.Compare(distance(a.group.FirstReleaseDate, wanted.reference), distance(b.group.FirstReleaseDate, wanted.reference)),
			cmp.Compare(a.group.ID, b.group.ID),
		)
	})
	return out[:min(len(out), maxCandidates)], nil
}

func (s *Service) trackCandidates(ctx context.Context, wanted wantedRelease) ([]candidate, error) {
	recordings, err := s.catalog.FindRecordings(ctx, baseTitle(wanted.title), wanted.filter())
	if err != nil {
		return nil, err
	}
	var all []candidate
	for _, recording := range recordings {
		title := titleSimilarity(wanted.title, recording.Title)
		for _, release := range recording.Releases {
			if release.Status != "Official" || release.ReleaseGroup.ID == "" {
				continue
			}
			group := release.ReleaseGroup
			group.FirstReleaseDate = release.Date
			artist := artistSimilarity(wanted.artists, recording.ArtistCredit, wanted.releasedNear(release.Date))
			all = append(all, candidate{group: group, recordingID: recording.ID, confidence: title * artist})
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
	month, day := cmp.Or(d.GetMonth(), 7), cmp.Or(d.GetDay(), 1)
	return time.Date(int(d.GetYear()), time.Month(month), int(day), 0, 0, 0, 0, time.UTC)
}

func titleSimilarity(wanted, found string) float64 {
	full := similarity(normalize(wanted), normalize(found))
	base := similarity(normalize(baseTitle(wanted)), normalize(baseTitle(found)))
	return max(full, base*decoratedTitleScore)
}

func artistSimilarity(wanted []wantedArtist, credits []musicbrainz.ArtistCredit, near bool) float64 {
	var total float64
	var credited string
	for _, c := range credits {
		credited += c.Name + c.JoinPhrase
	}
	var names []string
	for _, artist := range wanted {
		names = append(names, artist.name)
		var best float64
		for _, c := range credits {
			best = max(best, artist.similarity(c, near))
		}
		total += best
	}
	joined := similarity(withoutConnectors(strings.Join(names, " ")), withoutConnectors(credited))
	return max(total/float64(len(wanted)), joined)
}

func (w wantedArtist) similarity(credit musicbrainz.ArtistCredit, near bool) float64 {
	if slices.Contains(w.ids, credit.Artist.ID) {
		return 1
	}
	names := []string{credit.Name, credit.Artist.Name}
	for _, alias := range credit.Artist.Aliases {
		names = append(names, alias.Name)
	}
	if last, first, ok := strings.Cut(credit.Artist.SortName, ", "); ok {
		names = append(names, first+" "+last)
	}
	var best float64
	for _, name := range names {
		if name == "" {
			continue
		}
		best = max(best,
			similarity(normalize(w.name), normalize(name)),
			similarity(normalize(withoutBrackets(w.name)), normalize(name))*decoratedTitleScore)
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
	for _, r := range norm.NFKD.String(strings.ToLower(text)) {
		switch {
		case r == '&':
			b.WriteString(" and ")
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			b.WriteRune(r)
		case r == '\'' || r == '’' || unicode.Is(unicode.Mn, r):
		default:
			b.WriteByte(' ')
		}
	}
	return cmp.Or(strings.Join(strings.Fields(b.String()), " "), strings.ToLower(strings.TrimSpace(text)))
}

func withoutConnectors(text string) string {
	words := strings.Fields(normalize(text))
	return strings.Join(slices.DeleteFunc(words, func(w string) bool { return connectors[w] }), " ")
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
