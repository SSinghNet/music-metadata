package metadata

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/proto"

	"github.com/SSinghNet/music-metadata/internal/httpx"
	"github.com/SSinghNet/music-metadata/internal/musicbrainz"
)

const (
	defaultPageSize = 25
	extraTimeout    = 8 * time.Second
)

var (
	ErrInvalid = errors.New("invalid request")
	mbidFormat = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
)

type Catalog interface {
	SearchArtists(ctx context.Context, text string, limit, offset int) (musicbrainz.Page[musicbrainz.Artist], error)
	SearchReleaseGroups(ctx context.Context, text string, types []string, limit, offset int) (musicbrainz.Page[musicbrainz.ReleaseGroup], error)
	SearchRecordings(ctx context.Context, text string, limit, offset int) (musicbrainz.Page[musicbrainz.Recording], error)
	FindArtists(ctx context.Context, name string) ([]musicbrainz.Artist, error)
	FindReleaseGroups(ctx context.Context, title string, artists musicbrainz.ArtistFilter) ([]musicbrainz.ReleaseGroup, error)
	FindReleaseGroupsByID(ctx context.Context, ids []string) ([]musicbrainz.ReleaseGroup, error)
	FindEditions(ctx context.Context, releaseGroupID, note string) ([]musicbrainz.Release, error)
	FindRecordings(ctx context.Context, title string, artists musicbrainz.ArtistFilter) ([]musicbrainz.Recording, error)
	Artist(ctx context.Context, id string) (musicbrainz.Artist, error)
	Label(ctx context.Context, id string) (musicbrainz.Label, error)
	ReleaseGroup(ctx context.Context, id string) (musicbrainz.ReleaseGroup, error)
	OfficialReleases(ctx context.Context, releaseGroupID string) ([]musicbrainz.Release, error)
	Release(ctx context.Context, id string) (musicbrainz.Release, error)
	Recording(ctx context.Context, id string) (musicbrainz.Recording, error)
	ReleaseGroupReleases(ctx context.Context, releaseGroupID string) ([]musicbrainz.Release, error)
	RecordingReleases(ctx context.Context, recordingID string) ([]musicbrainz.Release, error)
	ArtistReleaseGroups(ctx context.Context, artistID string, types []string, limit, offset int) (musicbrainz.Page[musicbrainz.ReleaseGroup], error)
}

type Subject struct {
	ID         string
	WikidataID string
}

type Extra interface {
	Source() pb.Source
	Artist(ctx context.Context, subject Subject) (*pb.Artist, error)
	Release(ctx context.Context, subject Subject) (*pb.Release, error)
	Label(ctx context.Context, subject Subject) (*pb.LabelDetails, error)
}

type Service struct {
	catalog  Catalog
	extras   []Extra
	inFlight lookups
}

func NewService(catalog Catalog, extras ...Extra) *Service {
	return &Service{catalog: catalog, extras: extras}
}

func (s *Service) Search(ctx context.Context, req *pb.SearchRequest) (*pb.SearchResponse, error) {
	if strings.TrimSpace(req.GetQuery()) == "" {
		return nil, invalid("query is required")
	}
	limit, offset, err := paging(req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	wantArtists, wantReleases, wantTracks := len(req.GetTypes()) == 0, len(req.GetTypes()) == 0, false
	for _, t := range req.GetTypes() {
		switch t {
		case pb.EntityType_ENTITY_TYPE_ARTIST:
			wantArtists = true
		case pb.EntityType_ENTITY_TYPE_RELEASE:
			wantReleases = true
		case pb.EntityType_ENTITY_TYPE_TRACK:
			wantTracks = true
		default:
			return nil, invalid("unknown entity type %v", t)
		}
	}
	releaseTypes, err := typeNames(req.GetReleaseTypes())
	if err != nil {
		return nil, err
	}
	if len(releaseTypes) > 0 && !wantReleases {
		return nil, invalid("release_types needs a search for releases")
	}

	var artists musicbrainz.Page[musicbrainz.Artist]
	var releases musicbrainz.Page[musicbrainz.ReleaseGroup]
	var tracks musicbrainz.Page[musicbrainz.Recording]
	group, groupCtx := errgroup.WithContext(ctx)
	if wantArtists {
		group.Go(Guard(func() error {
			var err error
			artists, err = s.catalog.SearchArtists(groupCtx, req.GetQuery(), limit, offset)
			return err
		}))
	}
	if wantReleases {
		group.Go(Guard(func() error {
			var err error
			releases, err = s.catalog.SearchReleaseGroups(groupCtx, req.GetQuery(), releaseTypes, limit, offset)
			return err
		}))
	}
	if wantTracks {
		group.Go(Guard(func() error {
			var err error
			tracks, err = s.catalog.SearchRecordings(groupCtx, req.GetQuery(), limit, offset)
			return err
		}))
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}

	resp := &pb.SearchResponse{TotalArtists: int32(artists.Total), TotalReleases: int32(releases.Total), TotalTracks: int32(tracks.Total)}
	for _, a := range artists.Items {
		resp.Artists = append(resp.Artists, artistSummary(a))
	}
	for _, rg := range releases.Items {
		resp.Releases = append(resp.Releases, releaseSummary(rg))
	}
	for _, recording := range tracks.Items {
		resp.Tracks = append(resp.Tracks, trackMatch(recording))
	}
	resp.NextPageToken = nextPageToken(limit, offset, max(artists.Total, releases.Total, tracks.Total))
	return resp, nil
}

func (s *Service) ListArtistReleases(ctx context.Context, req *pb.ListArtistReleasesRequest) (*pb.ListArtistReleasesResponse, error) {
	id, err := parseID(req.GetArtistId())
	if err != nil {
		return nil, err
	}
	limit, offset, err := paging(req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, err
	}
	types, err := typeNames(req.GetTypes())
	if err != nil {
		return nil, err
	}

	page, err := s.catalog.ArtistReleaseGroups(ctx, id, types, limit, offset)
	if err != nil {
		return nil, err
	}
	resp := &pb.ListArtistReleasesResponse{
		TotalReleases: int32(page.Total),
		NextPageToken: nextPageToken(limit, offset, page.Total),
	}
	for _, rg := range page.Items {
		resp.Releases = append(resp.Releases, releaseSummary(rg))
	}
	return resp, nil
}

func (s *Service) GetArtist(ctx context.Context, rawID string) (*pb.Artist, error) {
	id, err := parseID(rawID)
	if err != nil {
		return nil, err
	}
	return share(ctx, &s.inFlight, "artist/"+id, func(ctx context.Context) (*pb.Artist, error) {
		source, err := s.catalog.Artist(ctx, id)
		if err != nil {
			return nil, err
		}
		artist := artistMessage(source)
		subject := Subject{ID: source.ID, WikidataID: wikidataID(source.Relations)}
		artist.UnavailableSources = collect(ctx, s.extras, artist, func(ctx context.Context, e Extra) (*pb.Artist, error) {
			return e.Artist(ctx, subject)
		})
		return artist, nil
	})
}

func (s *Service) GetLabel(ctx context.Context, rawID string) (*pb.LabelDetails, error) {
	id, err := parseID(rawID)
	if err != nil {
		return nil, err
	}
	return share(ctx, &s.inFlight, "label/"+id, func(ctx context.Context) (*pb.LabelDetails, error) {
		source, err := s.catalog.Label(ctx, id)
		if err != nil {
			return nil, err
		}
		label := labelMessage(source)
		subject := Subject{ID: source.ID, WikidataID: wikidataID(source.Relations)}
		label.UnavailableSources = collect(ctx, s.extras, label, func(ctx context.Context, e Extra) (*pb.LabelDetails, error) {
			return e.Label(ctx, subject)
		})
		return label, nil
	})
}

func (s *Service) GetRelease(ctx context.Context, rawID, rawEditionID string) (*pb.Release, error) {
	id, err := parseID(rawID)
	if err != nil {
		return nil, err
	}
	var editionID string
	if rawEditionID != "" {
		if editionID, err = parseID(rawEditionID); err != nil {
			return nil, err
		}
	}
	return share(ctx, &s.inFlight, "release/"+id+"/"+editionID, func(ctx context.Context) (*pb.Release, error) {
		source, err := s.catalog.ReleaseGroup(ctx, id)
		if err != nil {
			return nil, err
		}
		release := releaseMessage(source)
		subject := Subject{ID: source.ID, WikidataID: wikidataID(source.Relations)}

		var edition *musicbrainz.Release
		group, groupCtx := errgroup.WithContext(ctx)
		group.Go(Guard(func() error {
			var err error
			edition, err = s.edition(groupCtx, source, editionID)
			return err
		}))
		var unavailable []pb.Source
		group.Go(Guard(func() error {
			unavailable = collect(groupCtx, s.extras, release, func(ctx context.Context, e Extra) (*pb.Release, error) {
				return e.Release(ctx, subject)
			})
			return nil
		}))
		if err := group.Wait(); err != nil {
			return nil, err
		}
		if edition != nil {
			release.Edition = editionMessage(*edition)
			if editionID != "" && edition.CoverArt.Front {
				release.CoverArtUrl = editionCoverURL(edition.ID)
			}
		}
		release.UnavailableSources = unavailable
		return release, nil
	})
}

func (s *Service) ListEditions(ctx context.Context, rawReleaseID string) ([]*pb.EditionSummary, error) {
	id, err := parseID(rawReleaseID)
	if err != nil {
		return nil, err
	}
	return share(ctx, &s.inFlight, "editions/"+id, func(ctx context.Context) ([]*pb.EditionSummary, error) {
		releases, err := s.catalog.ReleaseGroupReleases(ctx, id)
		return editionSummaries(releases), err
	})
}

func (s *Service) GetTrack(ctx context.Context, rawID string) (*pb.Recording, error) {
	id, err := parseID(rawID)
	if err != nil {
		return nil, err
	}
	return share(ctx, &s.inFlight, "track/"+id, func(ctx context.Context) (*pb.Recording, error) {
		source, err := s.catalog.Recording(ctx, id)
		if err != nil {
			return nil, err
		}
		if len(source.Releases) >= musicbrainz.LookupReleasesCap {
			if source.Releases, err = s.catalog.RecordingReleases(ctx, source.ID); err != nil {
				return nil, err
			}
		}
		return recordingMessage(source), nil
	})
}

func (s *Service) edition(ctx context.Context, rg musicbrainz.ReleaseGroup, editionID string) (*musicbrainz.Release, error) {
	if editionID != "" {
		release, err := s.catalog.Release(ctx, editionID)
		if err != nil {
			return nil, err
		}
		if release.ReleaseGroup.ID != rg.ID {
			return nil, invalid("edition %s does not belong to release %s", editionID, rg.ID)
		}
		return &release, nil
	}
	releases := rg.Releases
	if len(releases) >= musicbrainz.LookupReleasesCap {
		official, err := s.catalog.OfficialReleases(ctx, rg.ID)
		if err != nil {
			return nil, err
		}
		if len(official) > 0 {
			releases = official
		}
	}
	if len(releases) == 0 {
		return nil, nil
	}
	release, err := s.catalog.Release(ctx, representative(rg.Title, releases).ID)
	if errors.Is(err, httpx.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &release, nil
}

func representative(title string, releases []musicbrainz.Release) musicbrainz.Release {
	title = normalize(title)
	return slices.MinFunc(releases, func(a, b musicbrainz.Release) int {
		return cmp.Or(
			trueFirst(a.Status == "Official", b.Status == "Official"),
			trueFirst(normalize(a.Title) == title, normalize(b.Title) == title),
			cmp.Compare(sortableDate(a.Date), sortableDate(b.Date)),
			cmp.Compare(a.ID, b.ID),
		)
	})
}

func collect[T proto.Message](ctx context.Context, extras []Extra, into T, fetch func(context.Context, Extra) (T, error)) []pb.Source {
	ctx, cancel := context.WithTimeout(ctx, extraTimeout)
	defer cancel()

	partials := make([]T, len(extras))
	errs := make([]error, len(extras))
	var group errgroup.Group
	for i, extra := range extras {
		group.Go(func() error {
			errs[i] = Guard(func() (err error) {
				partials[i], err = fetch(ctx, extra)
				return err
			})()
			return nil
		})
	}
	group.Wait()

	var unavailable []pb.Source
	for i, extra := range extras {
		if partials[i].ProtoReflect().IsValid() {
			proto.Merge(into, partials[i])
		}
		if errs[i] != nil {
			log.Printf("%v: %v", extra.Source(), errs[i])
			unavailable = append(unavailable, extra.Source())
		}
	}
	return unavailable
}

func typeNames(types []pb.ReleaseType) ([]string, error) {
	var names []string
	for _, t := range types {
		name, ok := releaseTypeNames[t]
		if !ok {
			return nil, invalid("unknown release type %v", t)
		}
		names = append(names, name)
	}
	return names, nil
}

func parseID(raw string) (string, error) {
	id := strings.ToLower(strings.TrimSpace(raw))
	if !mbidFormat.MatchString(id) {
		return "", invalid("id must be a MusicBrainz ID")
	}
	return id, nil
}

func paging(pageSize int32, token string) (limit, offset int, err error) {
	if pageSize < 0 {
		return 0, 0, invalid("page_size must not be negative")
	}
	limit = min(cmp.Or(int(pageSize), defaultPageSize), musicbrainz.MaxPageSize)
	if token == "" {
		return limit, 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return 0, 0, invalid("page_token is not valid")
	}
	offset, err = strconv.Atoi(string(raw))
	if err != nil || offset < 0 {
		return 0, 0, invalid("page_token is not valid")
	}
	return limit, offset, nil
}

func nextPageToken(limit, offset, total int) string {
	if offset+limit >= total {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset + limit)))
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}
