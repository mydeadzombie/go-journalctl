package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	pb "gojournalctl/proto"
	"gojournalctl/server"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

var (
	port = flag.String("port", "50051", "The server port")
	addr = flag.String("addr", "localhost", "The server address")
)

func main() {
	flag.Parse()

	// Create listener
	lis, err := net.Listen("tcp", fmt.Sprintf("%s:%s", *addr, *port))
	if err != nil {
		log.Fatalf("Failed to listen: %v", err)
	}

	// Create gRPC server
	s := grpc.NewServer()

	// Register journalctl service
	journalctlServer := server.NewJournalctlServer()
	pb.RegisterJournalctlServiceServer(s, journalctlServer)

	// Register reflection service on gRPC server
	reflection.Register(s)

	// Setup graceful shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)

	go func() {
		fmt.Printf("Starting gRPC server on %s:%s\n", *addr, *port)
		if err := s.Serve(lis); err != nil {
			log.Fatalf("Failed to serve: %v", err)
		}
	}()

	// Wait for stop signal
	<-stop
	fmt.Println("\nShutting down gRPC server...")
	s.GracefulStop()
	fmt.Println("Server stopped gracefully")
}
