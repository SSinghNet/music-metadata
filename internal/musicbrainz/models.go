package musicbrainz

type MBRelease struct {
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
}

type MBArtist struct {
	Id       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Country  string `json:"country"`
	LifeSpan struct {
		Begin string `json:"begin"`
		End   string `json:"end"`
		Ended bool   `json:"ended"`
	} `json:"life-span"`

	Disambiguation string `json:"disambiguation"`
	Aliases        []struct {
		Name string `json:"name"`
	}
}

type MBReleaseGroupSearchResponse struct {
	Count    int         `json:"count"`
	Offset   int         `json:"offset"`
	Releases []MBRelease `json:"release-groups"`
}

type MBArtistSearchResponse struct {
	Count   int        `json:"count"`
	Offset  int        `json:"offset"`
	Artists []MBArtist `json:"artists"`
}
