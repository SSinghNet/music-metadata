package wikipedia

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/SSinghNet/music-metadata/internal/httpx"
)

const (
	DefaultWikidataURL  = "https://www.wikidata.org/w/api.php"
	DefaultWikipediaURL = "https://en.wikipedia.org/api/rest_v1"
	DefaultCommonsURL   = "https://commons.wikimedia.org/w/api.php"
	License             = "CC BY-SA 4.0"
)

type Summary struct {
	Text          string
	PageURL       string
	OriginalImage string
}

type Client struct {
	wikidataURL, wikipediaURL, commonsURL string
	http                                  *httpx.Client
}

func New(wikidataURL, wikipediaURL, commonsURL, userAgent string) *Client {
	return &Client{
		wikidataURL:  wikidataURL,
		wikipediaURL: wikipediaURL,
		commonsURL:   commonsURL,
		http: httpx.New(httpx.Options{
			UserAgent: userAgent,
			Interval:  300 * time.Millisecond,
			Timeout:   5 * time.Second,
			Attempts:  2,
			Backoff:   500 * time.Millisecond,
		}),
	}
}

func (c *Client) Summary(ctx context.Context, wikidataID string) (Summary, error) {
	title, err := c.englishTitle(ctx, wikidataID)
	if err != nil || title == "" {
		return Summary{}, err
	}

	var page struct {
		Type        string `json:"type"`
		Extract     string `json:"extract"`
		ContentURLs struct {
			Desktop struct {
				Page string `json:"page"`
			} `json:"desktop"`
		} `json:"content_urls"`
		OriginalImage struct {
			Source string `json:"source"`
		} `json:"originalimage"`
	}
	path := url.PathEscape(strings.ReplaceAll(title, " ", "_"))
	if err := c.http.Get(ctx, c.wikipediaURL+"/page/summary/"+path, &page); err != nil {
		return Summary{}, err
	}
	if page.Type == "" {
		return Summary{}, errors.New("wikipedia returned a summary without a type")
	}
	if page.Type != "standard" {
		return Summary{}, nil
	}
	return Summary{
		Text:          page.Extract,
		PageURL:       page.ContentURLs.Desktop.Page,
		OriginalImage: page.OriginalImage.Source,
	}, nil
}

func (c *Client) englishTitle(ctx context.Context, wikidataID string) (string, error) {
	var out struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
		Entities map[string]struct {
			Sitelinks map[string]struct {
				Title string `json:"title"`
			} `json:"sitelinks"`
		} `json:"entities"`
	}
	params := url.Values{
		"action":     {"wbgetentities"},
		"ids":        {wikidataID},
		"props":      {"sitelinks"},
		"sitefilter": {"enwiki"},
		"redirects":  {"yes"},
		"format":     {"json"},
	}
	if err := c.http.Get(ctx, c.wikidataURL+"?"+params.Encode(), &out); err != nil {
		return "", err
	}
	if out.Error.Code == "no-such-entity" {
		return "", nil
	}
	if out.Error.Code != "" || len(out.Entities) == 0 {
		return "", fmt.Errorf("wikidata returned no entity, error code %q", out.Error.Code)
	}
	for _, entity := range out.Entities {
		return entity.Sitelinks["enwiki"].Title, nil
	}
	return "", nil
}
