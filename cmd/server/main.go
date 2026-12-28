package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/SSinghNet/music-metadata/internal/metadata"
	"github.com/SSinghNet/music-metadata/internal/server"
)

func main() {
	grpcPort := cmp.Or(os.Getenv("GRPC_PORT"), "9090")
	listener, err := net.Listen("tcp", ":"+grpcPort)
	if err != nil {
		log.Fatalf("grpc: %v", err)
	}
	grpcSrv := server.NewGRPC(metadata.NewLiveService(os.Getenv("USER_AGENT")))

	conn, err := grpc.NewClient("localhost:"+grpcPort, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("gateway: %v", err)
	}
	defer conn.Close()
	gateway, err := server.NewGateway(context.Background(), conn)
	if err != nil {
		log.Fatalf("gateway: %v", err)
	}
	httpSrv := &http.Server{
		Addr:              ":" + cmp.Or(os.Getenv("PORT"), "8081"),
		Handler:           gateway,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("grpc listening on %s", listener.Addr())
		if err := grpcSrv.Serve(listener); err != nil {
			log.Fatalf("grpc: %v", err)
		}
	}()
	go func() {
		log.Printf("http listening on %s", httpSrv.Addr)
		if err := httpSrv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http: %v", err)
		}
	}()

	<-sigCtx.Done()
	log.Print("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
	stopForced := context.AfterFunc(shutdownCtx, grpcSrv.Stop)
	defer stopForced()
	grpcSrv.GracefulStop()
}
