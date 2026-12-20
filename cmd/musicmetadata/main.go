package main

import (
	"flag"
	"fmt"
	"musicmetadata/internal/musicbrainz"
)

func main() {
	query := flag.String("query", "", "Generic Query")

	flag.Parse()
	if len(*query) < 1 {
		return
	}

	fmt.Println(musicbrainz.MBSearchForArtist(*query))
	fmt.Println(musicbrainz.MBSearchForRelease(*query))
}
