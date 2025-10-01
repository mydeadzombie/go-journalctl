.PHONY: proto build server client clean test

# Generate protobuf code
proto:
	protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/journalctl.proto

# Build all binaries
build:
	mkdir -p bin
	go build -o bin/gojournalctl-server .


# Run the gRPC server
server: build
	sudo ./bin/gojournalctl-server

# Clean build artifacts
clean:
	rm -rf bin/
	rm -f proto/*.pb.go

# Install dependencies
deps:
	go mod tidy
	go mod download

# Format code
fmt:
	go fmt ./...

# Lint code
lint:
	golangci-lint run

