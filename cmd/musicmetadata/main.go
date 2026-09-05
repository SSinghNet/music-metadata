package main

import "musicmetadata/internal/musicbrainz"

// "fmt"
// "flag"

func main() {
	// query := flag.String("query", "", "Generic Query")
	// name := flag.String("name", "", "Release Name")
	// artists := flag.String("artists", "", "Artist Names seperated by ;")
	// album := flag.String("album", "", "Album Name")
	// year := flag.Int("year", 0, "Release Year")
	// releaseType := flag.String("type", "track", "Type of Release")

	// flag.Parse()

	// fmt.Println(*name)
	// fmt.Println(*artists)
	// fmt.Println(*album)
	// fmt.Println(*year)
	// MBSearchForRelease("fuck me eyes")
	musicbrainz.MBSearchForArtist("The Beatles")
}
