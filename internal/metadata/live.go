package metadata

import (
	"github.com/SSinghNet/music-metadata/internal/listenbrainz"
	"github.com/SSinghNet/music-metadata/internal/musicbrainz"
	"github.com/SSinghNet/music-metadata/internal/wikipedia"
)

func NewLiveService(userAgent string) *Service {
	return NewService(
		musicbrainz.New(musicbrainz.DefaultBaseURL, userAgent),
		ListenBrainz{listenbrainz.New(listenbrainz.DefaultBaseURL, listenbrainz.DefaultLabsBaseURL, userAgent)},
		Wikipedia{wikipedia.New(wikipedia.DefaultWikidataURL, wikipedia.DefaultWikipediaURL, wikipedia.DefaultCommonsURL, userAgent)},
	)
}
