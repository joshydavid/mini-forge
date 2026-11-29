// Command grpcserver is the Mini-Forge gRPC API: the same services as the
// REST server, served over gRPC on :50051.
package main

import (
	"context"
	"log"
	"net"
	"os"

	"github.com/joho/godotenv"
	pb "github.com/joshydavid/mini-forge/backend/gen/miniforge/v1"
	"github.com/joshydavid/mini-forge/backend/internal/grpcserver"
	"github.com/joshydavid/mini-forge/backend/internal/store"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	_ = godotenv.Load()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	ctx := context.Background()
	st, err := store.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("could not connect to postgres: %v", err)
	}

	lis, err := net.Listen("tcp", ":50051")
	if err != nil {
		log.Fatalf("could not listen: %v", err)
	}

	srv := grpc.NewServer()
	pb.RegisterServiceServiceServer(srv, &grpcserver.Server{Store: st})
	reflection.Register(srv)

	log.Println("listening on :50051")
	log.Fatal(srv.Serve(lis))
}
