package musicbrainz

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
)

// func (res AlbumSearchResponse) String() (string) {
// 	output := ""
// 	output += fmt.Sprintf("Count: %d, Offset: %d\n", res.Count, res.Offset)
// 	for _, r := range res.Releases {
// 		output += fmt.Sprintf("Id: %s, Title: %s \n", r.Id, r.Title)
// 	}

// 	return output;
// }

func urlBuilder(endpoint string, query string) string {
	escapedQuery := url.QueryEscape(query)
	const baseUrl = "https://musicbrainz.org/ws/2"

	return fmt.Sprintf("%s/%s/?query=%s&fmt=json", baseUrl, endpoint, escapedQuery)
}

func callEndpoint[T any](endpoint string, query string, _ T) (T, error) {
	resp, err := http.Get(urlBuilder(endpoint, query))
	if err != nil {
		var zero T
		return zero, err
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		var zero T
		return zero, err
	}

	var structRes T
	err = json.Unmarshal(bodyBytes, &structRes)
	if err != nil {
		var zero T
		return zero, err
	}

	return structRes, err
}

func MBSearchForRelease(query string) []MBRelease {
	endpoint := "release-group"
	var returnType MBReleaseGroupSearchResponse

	structRes, err := callEndpoint(endpoint, query, returnType)
	if err != nil {
		log.Fatal(err)
	}

	return structRes.Releases
}

func MBSearchForArtist(query string) []MBArtist {
	endpoint := "artist"
	resp, err := http.Get(urlBuilder(endpoint, query))
	if err != nil {
		log.Fatal(err)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatal(err)
	}

	var structRes MBArtistSearchResponse
	err = json.Unmarshal(bodyBytes, &structRes)
	if err != nil {
		log.Fatal(err)
	}

	return structRes.Artists
}
