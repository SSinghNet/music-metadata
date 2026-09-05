package musicbrainz

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
)

type MBReleaseGroupSearchResponse struct {
	Count    int `json:"count"`
	Offset   int `json:"offset"`
	Releases []struct {
		Id          string `json:"id"`
		Title       string `json:"title"`
		ReleaseDate string `json:"first-release-date"`
		PrimaryType string `json:"primary-type"`

		Artists []struct {
			Name   string `json:"name"`
			Artist struct {
				Id string `json:"id"`
			} `json:"artist"`
			Disambiguation string `json:"disambiguation"`

			Aliases []struct {
				Name string `json:"name"`
			}
		} `json:"artist-credit"`

		Label []struct {
			CatalogNumber string `json:"catalog-number"`
			Label         struct {
				Id   string `json:"id"`
				Name string `json:"name"`
			} `json:"label"`
		} `json:"label-info"`

		ArtistCreditId string `json:"artist-credit-id"`
		Releases       []struct {
			Id     string `json:"id"`
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"releases"`
	} `json:"release-groups"`
}

type MBArtistSearchResponse struct {
	Count   int `json:"count"`
	Offset  int `json:"offset"`
	Artists []struct {
		Id       string `json:"id"`
		Name     string `json:"name"`
		Type     string `json:"type"`
		Country  string `json:"country"`
		LifeSpan struct {
			Begin string `json:"begin"`
			End   string `json:"end"`
			Ended bool `json:"ended"`
		} `json:"life-span"`

		Disambiguation string `json:"disambiguation"`
		Aliases        []struct {
			Name string `json:"name"`
		}
	} `json:"artists"`
}

// func (res AlbumSearchResponse) String() (string) {
// 	output := ""
// 	output += fmt.Sprintf("Count: %d, Offset: %d\n", res.Count, res.Offset)
// 	for _, r := range res.Releases {
// 		output += fmt.Sprintf("Id: %s, Title: %s \n", r.Id, r.Title)
// 	}

// 	return output;
// }

func MBSearchForRelease(query string) {
	escapedQuery := url.QueryEscape(query)
	resp, err := http.Get("https://musicbrainz.org/ws/2/release-group/?query=" + escapedQuery + "&fmt=json")
	if err != nil {
		log.Fatal(err)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatal(err)
	}

	var structRes MBReleaseGroupSearchResponse
	json.Unmarshal(bodyBytes, &structRes)

	fmt.Println(structRes.Releases[0])
}

func MBSearchForArtist(query string) {
	escapedQuery := url.QueryEscape(query)
	resp, err := http.Get("https://musicbrainz.org/ws/2/artist/?query=" + escapedQuery + "&fmt=json")
	if err != nil {
		log.Fatal(err)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatal(err)
	}

	var structRes MBArtistSearchResponse
	json.Unmarshal(bodyBytes, &structRes)

	fmt.Println(structRes.Artists[0])
}
