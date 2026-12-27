package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	pb "github.com/SSinghNet/music-contracts/gen/go/music/metadata/v1"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/SSinghNet/music-metadata/internal/metadata"
)

const longestSearch = 30 * time.Second

func main() {
	query := flag.String("query", "", "artist or release to search for")
	flag.Parse()
	if *query == "" {
		flag.Usage()
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, longestSearch)
	defer cancel()
	resp, err := metadata.NewLiveService(os.Getenv("USER_AGENT")).Search(ctx, &pb.SearchRequest{Query: *query})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(protojson.MarshalOptions{Multiline: true, UseProtoNames: true}.Format(resp))
}
