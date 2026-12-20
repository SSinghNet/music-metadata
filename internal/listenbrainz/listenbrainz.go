package listenbrainz

import (
	"context"
	"net/url"
	"time"

	"github.com/SSinghNet/music-metadata/internal/httpx"
)

const (
	DefaultBaseURL     = "https://api.listenbrainz.org/1"
	DefaultLabsBaseURL = "https://labs.api.listenbrainz.org"
	similarAlgorithm   = "session_based_days_7500_session_300_contribution_5_threshold_10_limit_100_filter_True_skip_30"
)

type Popularity struct {
	ListenCount   *int64 `json:"total_listen_count"`
	ListenerCount *int64 `json:"total_user_count"`
}

type SimilarArtist struct {
	ID   string `json:"artist_mbid"`
	Name string `json:"name"`
}

type Client struct {
	baseURL, labsBaseURL string
	api, labs            *httpx.Client
}

func New(baseURL, labsBaseURL, userAgent string) *Client {
	opts := httpx.Options{
		UserAgent:         userAgent,
		Interval:          time.Second,
		Timeout:           5 * time.Second,
		Attempts:          2,
		Backoff:           500 * time.Millisecond,
		FollowRateHeaders: true,
	}
	return &Client{baseURL: baseURL, labsBaseURL: labsBaseURL, api: httpx.New(opts), labs: httpx.New(opts)}
}

func (c *Client) ArtistPopularity(ctx context.Context, id string) (Popularity, error) {
	return c.popularity(ctx, "artist", "artist_mbids", id)
}

func (c *Client) ReleaseGroupPopularity(ctx context.Context, id string) (Popularity, error) {
	return c.popularity(ctx, "release-group", "release_group_mbids", id)
}

func (c *Client) popularity(ctx context.Context, entity, field, id string) (Popularity, error) {
	var out []Popularity
	err := c.api.Post(ctx, c.baseURL+"/popularity/"+entity, map[string][]string{field: {id}}, &out)
	if err != nil || len(out) == 0 {
		return Popularity{}, err
	}
	return out[0], nil
}

func (c *Client) SimilarArtists(ctx context.Context, id string) ([]SimilarArtist, error) {
	var out []SimilarArtist
	params := url.Values{"artist_mbids": {id}, "algorithm": {similarAlgorithm}}
	err := c.labs.Get(ctx, c.labsBaseURL+"/similar-artists/json?"+params.Encode(), &out)
	return out, err
}
