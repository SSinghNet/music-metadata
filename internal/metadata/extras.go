package metadata

import (
	"context"
	"errors"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"
	"golang.org/x/sync/errgroup"

	"github.com/SSinghNet/music-metadata/internal/httpx"
	"github.com/SSinghNet/music-metadata/internal/listenbrainz"
	"github.com/SSinghNet/music-metadata/internal/wikipedia"
)

const maxSimilarArtists = 10

type ListenBrainz struct{ Client *listenbrainz.Client }

func (ListenBrainz) Source() pb.Source { return pb.Source_SOURCE_LISTENBRAINZ }

func (l ListenBrainz) Artist(ctx context.Context, subject Subject) (*pb.Artist, error) {
	var popularity listenbrainz.Popularity
	var similar []listenbrainz.SimilarArtist
	var popularityErr, similarErr error
	var group errgroup.Group
	group.Go(func() error {
		popularityErr = Guard(func() (err error) {
			popularity, err = l.Client.ArtistPopularity(ctx, subject.ID)
			return err
		})()
		return nil
	})
	group.Go(func() error {
		similarErr = Guard(func() (err error) {
			similar, err = l.Client.SimilarArtists(ctx, subject.ID)
			return err
		})()
		return nil
	})
	group.Wait()

	out := &pb.Artist{ListeningStats: listeningStats(popularity)}
	for _, a := range similar[:min(len(similar), maxSimilarArtists)] {
		out.SimilarArtists = append(out.SimilarArtists, &pb.ArtistRef{Id: a.ID, Name: a.Name})
	}
	return out, errors.Join(popularityErr, similarErr)
}

func (l ListenBrainz) Release(ctx context.Context, subject Subject) (*pb.Release, error) {
	popularity, err := l.Client.ReleaseGroupPopularity(ctx, subject.ID)
	return &pb.Release{ListeningStats: listeningStats(popularity)}, err
}

func (ListenBrainz) Label(context.Context, Subject) (*pb.LabelDetails, error) { return nil, nil }

func listeningStats(p listenbrainz.Popularity) *pb.ListeningStats {
	if p.ListenCount == nil || p.ListenerCount == nil {
		return nil
	}
	return &pb.ListeningStats{ListenCount: *p.ListenCount, ListenerCount: *p.ListenerCount}
}

type Wikipedia struct{ Client *wikipedia.Client }

func (Wikipedia) Source() pb.Source { return pb.Source_SOURCE_WIKIPEDIA }

func (w Wikipedia) Artist(ctx context.Context, subject Subject) (*pb.Artist, error) {
	summary, err := w.summary(ctx, subject)
	artist := &pb.Artist{Bio: sourcedText(summary)}
	if err != nil {
		return artist, err
	}
	image, err := w.Client.Image(ctx, summary.OriginalImage)
	if err != nil || image == (wikipedia.Image{}) {
		return artist, err
	}
	artist.ImageUrl = image.URL
	artist.ImageCredit = &pb.ImageCredit{Author: image.Author, License: image.License, LicenseUrl: image.LicenseURL, SourceUrl: image.PageURL}
	return artist, nil
}

func (w Wikipedia) Release(ctx context.Context, subject Subject) (*pb.Release, error) {
	summary, err := w.summary(ctx, subject)
	return &pb.Release{Description: sourcedText(summary)}, err
}

func (w Wikipedia) Label(ctx context.Context, subject Subject) (*pb.LabelDetails, error) {
	summary, err := w.summary(ctx, subject)
	return &pb.LabelDetails{Description: sourcedText(summary)}, err
}

func (w Wikipedia) summary(ctx context.Context, subject Subject) (wikipedia.Summary, error) {
	if subject.WikidataID == "" {
		return wikipedia.Summary{}, nil
	}
	summary, err := w.Client.Summary(ctx, subject.WikidataID)
	if errors.Is(err, httpx.ErrNotFound) {
		return wikipedia.Summary{}, nil
	}
	return summary, err
}

func sourcedText(s wikipedia.Summary) *pb.SourcedText {
	if s.Text == "" {
		return nil
	}
	return &pb.SourcedText{Text: s.Text, SourceUrl: s.PageURL, License: wikipedia.License}
}
