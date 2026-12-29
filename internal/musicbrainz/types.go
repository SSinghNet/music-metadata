package musicbrainz

type Artist struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	SortName       string     `json:"sort-name"`
	Type           string     `json:"type"`
	Country        string     `json:"country"`
	Disambiguation string     `json:"disambiguation"`
	Area           *Area      `json:"area"`
	LifeSpan       LifeSpan   `json:"life-span"`
	Aliases        []Alias    `json:"aliases"`
	Genres         []Genre    `json:"genres"`
	Rating         Rating     `json:"rating"`
	Relations      []Relation `json:"relations"`
}

type Area struct {
	Name string `json:"name"`
}

type LifeSpan struct {
	Begin string `json:"begin"`
	End   string `json:"end"`
	Ended bool   `json:"ended"`
}

type Alias struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

type Genre struct {
	Name  string `json:"name"`
	Count int32  `json:"count"`
}

type Rating struct {
	Value *float64 `json:"value"`
	Votes int32    `json:"votes-count"`
}

type Relation struct {
	Type      string `json:"type"`
	Direction string `json:"direction"`
	Ended     bool   `json:"ended"`
	Label     *Label `json:"label"`
	URL       struct {
		Resource string `json:"resource"`
	} `json:"url"`
}

type ArtistCredit struct {
	Name       string `json:"name"`
	JoinPhrase string `json:"joinphrase"`
	Artist     Artist `json:"artist"`
}

type ReleaseGroup struct {
	ID               string         `json:"id"`
	Title            string         `json:"title"`
	Disambiguation   string         `json:"disambiguation"`
	PrimaryType      string         `json:"primary-type"`
	SecondaryTypes   []string       `json:"secondary-types"`
	FirstReleaseDate string         `json:"first-release-date"`
	ArtistCredit     []ArtistCredit `json:"artist-credit"`
	Genres           []Genre        `json:"genres"`
	Rating           Rating         `json:"rating"`
	Relations        []Relation     `json:"relations"`
	Releases         []Release      `json:"releases"`
}

type Release struct {
	ID             string         `json:"id"`
	Title          string         `json:"title"`
	Disambiguation string         `json:"disambiguation"`
	Status         string         `json:"status"`
	Date           string         `json:"date"`
	Country        string         `json:"country"`
	Barcode        string         `json:"barcode"`
	ArtistCredit   []ArtistCredit `json:"artist-credit"`
	LabelInfo      []LabelInfo    `json:"label-info"`
	Media          []Medium       `json:"media"`
	ReleaseGroup   ReleaseGroup   `json:"release-group"`
	CoverArt       CoverArt       `json:"cover-art-archive"`
}

type CoverArt struct {
	Front bool `json:"front"`
}

type LabelInfo struct {
	CatalogNumber string `json:"catalog-number"`
	Label         *Label `json:"label"`
}

type Label struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Country   string     `json:"country"`
	LifeSpan  LifeSpan   `json:"life-span"`
	Relations []Relation `json:"relations"`
}

type Medium struct {
	Position   int32   `json:"position"`
	Format     string  `json:"format"`
	TrackCount int32   `json:"track-count"`
	Title      string  `json:"title"`
	Tracks     []Track `json:"tracks"`
}

type Track struct {
	Position     int32          `json:"position"`
	Number       string         `json:"number"`
	Title        string         `json:"title"`
	Length       int64          `json:"length"`
	ArtistCredit []ArtistCredit `json:"artist-credit"`
	Recording    Recording      `json:"recording"`
}

type Recording struct {
	ID               string         `json:"id"`
	Title            string         `json:"title"`
	Disambiguation   string         `json:"disambiguation"`
	Length           int64          `json:"length"`
	FirstReleaseDate string         `json:"first-release-date"`
	ArtistCredit     []ArtistCredit `json:"artist-credit"`
	Releases         []Release      `json:"releases"`
}

type Page[T any] struct {
	Items []T
	Total int
}
