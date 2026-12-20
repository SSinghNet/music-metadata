package main

import (
	"flag"
	"fmt"
	"musicmetadata/internal/musicbrainz"
)

func main() {
	query := flag.String("query", "", "Generic Query")
	// name := flag.String("name", "", "Release Name")
	// artists := flag.String("artists", "", "Artist Names seperated by ;")
	// album := flag.String("album", "", "Album Name")
	// year := flag.Int("year", 0, "Release Year")
	// releaseType := flag.String("type", "track", "Type of Release")

	flag.Parse()
	if len(*query) < 1 {
		return
	}

	// fmt.Println(*name)
	// fmt.Println(*artists)
	// fmt.Println(*album)
	// fmt.Println(*year)

	fmt.Println(musicbrainz.MBSearchForArtist(*query))
	fmt.Println(musicbrainz.MBSearchForRelease(*query))
}
