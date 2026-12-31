package musicbrainz

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/SSinghNet/music-metadata/internal/httpx"
)

const (
	DefaultBaseURL    = "https://musicbrainz.org/ws/2"
	LookupReleasesCap = 25
	MaxPageSize       = 100
	requestInterval   = time.Second
	budgetRenewal     = 2 * time.Second
	callerDeadline    = 30 * time.Second
	attempts          = int(callerDeadline / requestInterval)
)

var errIncomplete = errors.New("musicbrainz returned an incomplete answer")

type Client struct {
	baseURL string
	http    *httpx.Client
}

func New(baseURL, userAgent string) *Client {
	return NewWithHTTP(baseURL, httpx.New(httpx.Options{
		UserAgent: userAgent,
		Interval:  requestInterval,
		Timeout:   15 * time.Second,
		Attempts:  attempts,
		Backoff:   time.Second,
		Renewal:   budgetRenewal,
	}))
}

func NewWithHTTP(baseURL string, client *httpx.Client) *Client {
	return &Client{baseURL: baseURL, http: client}
}

func (c *Client) SearchArtists(ctx context.Context, text string, limit, offset int) (Page[Artist], error) {
	var out struct {
		Count   int      `json:"count"`
		Artists []Artist `json:"artists"`
	}
	err := c.search(ctx, "artist", Escape(text), limit, offset, &out)
	return Page[Artist]{Items: out.Artists, Total: out.Count}, complete(out.Artists != nil, err)
}

func (c *Client) SearchReleaseGroups(ctx context.Context, text string, types []string, limit, offset int) (Page[ReleaseGroup], error) {
	query := "(" + everyWord(text, releaseGroupField) + ") OR (" + Escape(text) + ")"
	if len(types) > 0 {
		query = "(" + query + ") AND primarytype:(" + strings.Join(types, " OR ") + ")"
	}
	return c.searchReleaseGroups(ctx, query, limit, offset)
}

func (c *Client) SearchRecordings(ctx context.Context, text string, limit, offset int) (Page[Recording], error) {
	var out struct {
		Count      int         `json:"count"`
		Recordings []Recording `json:"recordings"`
	}
	err := c.search(ctx, "recording", everyWord(text, recordingField)+" AND status:official", limit, offset, &out)
	return Page[Recording]{Items: out.Recordings, Total: out.Count}, complete(out.Recordings != nil, err)
}

func everyWord(text string, anyField func(terms string) string) string {
	var clauses []string
	for _, word := range strings.Fields(text) {
		if strings.ContainsFunc(word, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
			clauses = append(clauses, anyField(":("+Escape(word)+")"))
		}
	}
	if len(clauses) == 0 {
		return anyField(":(" + Escape(text) + ")")
	}
	return strings.Join(clauses, " AND ")
}

func recordingField(terms string) string {
	return "(recording" + terms + " OR artist" + terms + " OR creditname" + terms + ")"
}

func releaseGroupField(terms string) string {
	titleOnly := "(releasegroup" + terms + "^5 AND NOT artist" + terms + ")"
	return "(artist" + terms + "^3 OR creditname" + terms + "^3 OR " + titleOnly + ")"
}

func (c *Client) FindArtists(ctx context.Context, name string) ([]Artist, error) {
	phrase := `"` + Escape(name) + `"~2`
	var out struct {
		Artists []Artist `json:"artists"`
	}
	err := c.search(ctx, "artist", "artist:"+phrase+" OR alias:"+phrase+" OR sortname:"+phrase, MaxPageSize, 0, &out)
	return out.Artists, complete(out.Artists != nil, err)
}

func (c *Client) FindReleaseGroups(ctx context.Context, title string, artists ArtistFilter) ([]ReleaseGroup, error) {
	query := "releasegroup:(" + Escape(title) + ") AND " + artists.clause()
	page, err := c.searchReleaseGroups(ctx, query, MaxPageSize, 0)
	return page.Items, err
}

func (c *Client) FindReleaseGroupsByID(ctx context.Context, ids []string) ([]ReleaseGroup, error) {
	page, err := c.searchReleaseGroups(ctx, "rgid:("+strings.Join(ids, " OR ")+")", len(ids), 0)
	return page.Items, err
}

func (c *Client) FindEditions(ctx context.Context, releaseGroupID, note string) ([]Release, error) {
	var out struct {
		Releases []Release `json:"releases"`
	}
	terms := ":(" + Escape(note) + ")"
	query := "rgid:" + releaseGroupID + " AND (release" + terms + " OR comment" + terms + ")"
	err := c.search(ctx, "release", query, MaxPageSize, 0, &out)
	return out.Releases, complete(out.Releases != nil, err)
}

func (c *Client) FindRecordings(ctx context.Context, title string, artists ArtistFilter) ([]Recording, error) {
	var out struct {
		Recordings []Recording `json:"recordings"`
	}
	query := "recording:(" + Escape(title) + ") AND " + artists.clause() +
		" AND status:official AND NOT secondarytype:live"
	err := c.search(ctx, "recording", query, MaxPageSize, 0, &out)
	return out.Recordings, complete(out.Recordings != nil, err)
}

func (c *Client) Artist(ctx context.Context, id string) (Artist, error) {
	var out Artist
	err := c.get(ctx, "artist/"+url.PathEscape(id), url.Values{"inc": {"aliases genres ratings url-rels"}}, &out)
	return out, complete(out.ID != "", err)
}

func (c *Client) Label(ctx context.Context, id string) (Label, error) {
	var out Label
	err := c.get(ctx, "label/"+url.PathEscape(id), url.Values{"inc": {"label-rels url-rels"}}, &out)
	return out, complete(out.ID != "", err)
}

func (c *Client) ReleaseGroup(ctx context.Context, id string) (ReleaseGroup, error) {
	var out ReleaseGroup
	params := url.Values{"inc": {"artist-credits releases genres ratings url-rels"}}
	err := c.get(ctx, "release-group/"+url.PathEscape(id), params, &out)
	return out, complete(out.ID != "", err)
}

func (c *Client) OfficialReleases(ctx context.Context, releaseGroupID string) ([]Release, error) {
	return c.browseReleases(ctx, url.Values{"release-group": {releaseGroupID}, "status": {"official"}})
}

func (c *Client) Release(ctx context.Context, id string) (Release, error) {
	var out Release
	params := url.Values{"inc": {"artist-credits labels recordings release-groups"}}
	err := c.get(ctx, "release/"+url.PathEscape(id), params, &out)
	return out, complete(out.ID != "", err)
}

func (c *Client) Recording(ctx context.Context, id string) (Recording, error) {
	var out Recording
	params := url.Values{"inc": {"artist-credits releases release-groups"}}
	err := c.get(ctx, "recording/"+url.PathEscape(id), params, &out)
	return out, complete(out.ID != "", err)
}

func (c *Client) RecordingReleases(ctx context.Context, recordingID string) ([]Release, error) {
	return c.browseReleases(ctx, url.Values{"recording": {recordingID}, "inc": {"artist-credits release-groups"}})
}

func (c *Client) ReleaseGroupReleases(ctx context.Context, releaseGroupID string) ([]Release, error) {
	return c.browseReleases(ctx, url.Values{"release-group": {releaseGroupID}, "inc": {"media"}})
}

func (c *Client) browseReleases(ctx context.Context, params url.Values) ([]Release, error) {
	var all []Release
	params.Set("limit", strconv.Itoa(MaxPageSize))
	for {
		var page struct {
			Count    int       `json:"release-count"`
			Releases []Release `json:"releases"`
		}
		params.Set("offset", strconv.Itoa(len(all)))
		err := c.get(ctx, "release", params, &page)
		if err = complete(page.Releases != nil, err); err != nil {
			return nil, err
		}
		all = append(all, page.Releases...)
		if len(page.Releases) == 0 || len(all) >= page.Count {
			return all, nil
		}
	}
}

func (c *Client) ArtistReleaseGroups(ctx context.Context, artistID string, types []string, limit, offset int) (Page[ReleaseGroup], error) {
	var out struct {
		Count         int            `json:"release-group-count"`
		ReleaseGroups []ReleaseGroup `json:"release-groups"`
	}
	params := url.Values{
		"artist":               {artistID},
		"inc":                  {"artist-credits"},
		"release-group-status": {"website-default"},
		"limit":                {strconv.Itoa(limit)},
		"offset":               {strconv.Itoa(offset)},
	}
	if len(types) > 0 {
		params.Set("type", strings.Join(types, "|"))
	}
	err := c.get(ctx, "release-group", params, &out)
	return Page[ReleaseGroup]{Items: out.ReleaseGroups, Total: out.Count}, complete(out.ReleaseGroups != nil, err)
}

func (c *Client) searchReleaseGroups(ctx context.Context, query string, limit, offset int) (Page[ReleaseGroup], error) {
	var out struct {
		Count         int            `json:"count"`
		ReleaseGroups []ReleaseGroup `json:"release-groups"`
	}
	err := c.search(ctx, "release-group", query, limit, offset, &out)
	return Page[ReleaseGroup]{Items: out.ReleaseGroups, Total: out.Count}, complete(out.ReleaseGroups != nil, err)
}

func (c *Client) search(ctx context.Context, entity, query string, limit, offset int, out any) error {
	return c.get(ctx, entity, url.Values{
		"query":  {query},
		"limit":  {strconv.Itoa(limit)},
		"offset": {strconv.Itoa(offset)},
	}, out)
}

func (c *Client) get(ctx context.Context, path string, params url.Values, out any) error {
	params.Set("fmt", "json")
	return c.http.Get(ctx, c.baseURL+"/"+path+"?"+params.Encode(), out)
}

func complete(answered bool, err error) error {
	if err == nil && !answered {
		return errIncomplete
	}
	return err
}

type ArtistFilter struct {
	Names []string
	IDs   []string
}

func (f ArtistFilter) clause() string {
	if len(f.IDs) > 0 {
		return "arid:(" + strings.Join(f.IDs, " OR ") + ")"
	}
	var parts []string
	for _, name := range f.Names {
		terms := ":(" + Escape(name) + ")"
		parts = append(parts, "artist"+terms, "creditname"+terms)
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

func Escape(text string) string {
	var b strings.Builder
	for _, r := range norm.NFC.String(strings.ToLower(text)) {
		if strings.ContainsRune(`+-&|!(){}[]^"~*?:\/`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
