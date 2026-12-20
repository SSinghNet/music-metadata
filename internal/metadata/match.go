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
)

var (
	bracketed  = regexp.MustCompile(`(?i)\s*[(\[][^)\]]*\b(feat|ft|featuring|with|deluxe|remaster|remastered|expanded|anniversary|edition|explicit|bonus|ep)\b[^)\]]*[)\]]`)
	trailing   = regexp.MustCompile(`(?i)\s+(ep|(feat\.?|ft\.?|featuring)\s.*)$`)
	connectors = map[string]bool{"and": true, "feat": true, "ft": true, "featuring": true, "with": true, "x": true}
)

type candidate struct {
	group       musicbrainz.ReleaseGroup
	recordingID string
	confidence  float64
}

func (s *Service) MatchRelease(ctx context.Context, req *pb.MatchReleaseRequest) (*pb.MatchReleaseResponse, error) {
	title := strings.TrimSpace(req.GetTitle())
	var artists []string
	for _, a := range req.GetArtists() {
		if a = strings.TrimSpace(a); a != "" {
			artists = append(artists, a)
		}
	}
	if title == "" || len(artists) == 0 {
		return nil, invalid("title and at least one artist are required")
	}

	var candidates []candidate
	var err error
	switch req.GetKind() {
	case pb.ReleaseKind_RELEASE_KIND_ALBUM:
		candidates, err = s.albumCandidates(ctx, title, artists, req.GetReferenceDate())
	case pb.ReleaseKind_RELEASE_KIND_TRACK:
		candidates, err = s.trackCandidates(ctx, title, artists)
	default:
		return nil, invalid("kind must be album or track")
	}
	if err != nil {
		return nil, err
	}

	resp := &pb.MatchReleaseResponse{}
	for _, c := range candidates {
		resp.Candidates = append(resp.Candidates, &pb.ReleaseMatch{
			Release:     releaseSummary(c.group),
			Confidence:  c.confidence,
			RecordingId: c.recordingID,
		})
	}
	if len(candidates) > 0 && candidates[0].confidence >= matchThreshold {
		resp.Match = resp.Candidates[0]
	}
	return resp, nil
}

func (s *Service) albumCandidates(ctx context.Context, title string, artists []string, reference *date.Date) ([]candidate, error) {
	groups, err := s.catalog.FindReleaseGroups(ctx, baseTitle(title), artists)
	if err != nil {
		return nil, err
	}
	var out []candidate
	for _, rg := range groups {
		confidence := titleSimilarity(title, rg.Title) * artistSimilarity(artists, rg.ArtistCredit)
		if rg.PrimaryType == "Single" {
			confidence *= singleForAlbumScore
		}
		out = append(out, candidate{group: rg, confidence: confidence})
	}
	slices.SortStableFunc(out, func(a, b candidate) int {
		return cmp.Or(
			cmp.Compare(b.confidence, a.confidence),
			cmp.Compare(len(a.group.SecondaryTypes), len(b.group.SecondaryTypes)),
			cmp.Compare(distance(a.group.FirstReleaseDate, reference), distance(b.group.FirstReleaseDate, reference)),
		)
	})
	return out[:min(len(out), maxCandidates)], nil
}

func (s *Service) trackCandidates(ctx context.Context, title string, artists []string) ([]candidate, error) {
	recordings, err := s.catalog.FindRecordings(ctx, baseTitle(title), artists)
	if err != nil {
		return nil, err
	}
	var all []candidate
	for _, recording := range recordings {
		confidence := titleSimilarity(title, recording.Title) * artistSimilarity(artists, recording.ArtistCredit)
		for _, release := range recording.Releases {
			if release.Status != "Official" || release.ReleaseGroup.ID == "" {
				continue
			}
			group := release.ReleaseGroup
			group.FirstReleaseDate = release.Date
			all = append(all, candidate{group: group, recordingID: recording.ID, confidence: confidence})
		}
	}
	slices.SortStableFunc(all, func(a, b candidate) int {
		return cmp.Or(
			cmp.Compare(b.confidence, a.confidence),
			cmp.Compare(len(a.group.SecondaryTypes), len(b.group.SecondaryTypes)),
			cmp.Compare(sortableDate(a.group.FirstReleaseDate), sortableDate(b.group.FirstReleaseDate)),
		)
	})

	var best []candidate
	var ids []string
	for _, c := range all {
		if len(best) < maxCandidates && !slices.Contains(ids, c.group.ID) {
			best = append(best, c)
			ids = append(ids, c.group.ID)
		}
	}
	if len(best) == 0 {
		return nil, nil
	}

	groups, err := s.catalog.FindReleaseGroupsByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range best {
		for _, rg := range groups {
			if rg.ID == best[i].group.ID {
				best[i].group = rg
			}
		}
	}
	return best, nil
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

func artistSimilarity(wanted []string, credits []musicbrainz.ArtistCredit) float64 {
	var total float64
	var credited string
	for _, c := range credits {
		credited += c.Name + c.JoinPhrase
	}
	for _, name := range wanted {
		var best float64
		for _, c := range credits {
			names := []string{c.Name, c.Artist.Name}
			for _, alias := range c.Artist.Aliases {
				names = append(names, alias.Name)
			}
			for _, candidate := range names {
				best = max(best, similarity(normalize(name), normalize(candidate)))
			}
		}
		total += best
	}
	joined := similarity(withoutConnectors(strings.Join(wanted, " ")), withoutConnectors(credited))
	return max(total/float64(len(wanted)), joined)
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
