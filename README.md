# GoJournalctl - gRPC Journal Service

A Go-based gRPC service that provides identical functionality to systemd's `journalctl` using the `go-systemd/sdjournal` library. This service allows you to query and stream journal entries over gRPC with full support for journalctl's command-line arguments and output formats.

## Features

### Core Journalctl Functionality
- ✅ **Show journal entries** with streaming output
- ✅ **Filtering options**: unit, boot, priority, facility, time range, grep patterns
- ✅ **Output formats**: short, short-precise, short-iso, verbose, json, cat
- ✅ **Position control**: cursor, since/until timestamps, reverse, follow
- ✅ **Boot management**: list boots, filter by boot ID
- ✅ **Field operations**: list field names and values
- ✅ **Disk usage**: calculate journal storage usage
- ✅ **Journal management**: sync, flush operations
- ✅ **REST API**: HTTP endpoints with JSON and raw text output
- ✅ **WebSocket streaming**: Real-time log streaming over WebSocket
- ✅ **Server-Sent Events**: HTTP streaming for web applications
- ✅ **Web Interface**: Interactive browser-based log viewer
- 🔄 **Additional features**: verify, rotate, vacuum, catalog operations (planned)

### gRPC Features
- **Streaming responses** for real-time log following
- **Command-line argument parsing** compatible with journalctl syntax
- **Structured protobuf messages** for easy integration
- **Error handling** with proper gRPC status codes
- **Graceful shutdown** with signal handling

## Architecture

```
┌─────────────────┐    HTTP/WS   ┌─────────────────┐    gRPC     ┌─────────────────┐    systemd    ┌─────────────────┐
│  Web Interface  │◄────────────►│  REST API       │◄───────────►│  gRPC Server    │◄─────────────►│   Journal API   │
│                 │              │                 │             │                 │               │                 │
│ - Browser UI    │              │ - HTTP Endpoints│             │ - Request Parse │               │ - Journal Files │
│ - WebSocket     │              │ - WebSocket     │             │ - Stream Handle │               │ - Log Entries   │
│ - Server Events │              │ - JSON/Raw Out  │             │ - Filter Apply  │               │ - Metadata      │
└─────────────────┘              └─────────────────┘             └─────────────────┘               └─────────────────┘
                                          ▲                               ▲
                                          │                               │
┌─────────────────┐    HTTP      ┌────────┘                               │
│  REST Clients   │◄─────────────┘                                        │
│                 │                                                       │
│ - curl/wget     │                                                       │
│ - REST Client   │              ┌─────────────────┐    gRPC     ┌────────┘
│ - Applications  │              │   gRPC Client   │◄────────────┘
└─────────────────┘              │                 │
                                 │ - CLI Interface │
                                 │ - Arg Parsing   │
                                 │ - Output Format │
                                 └─────────────────┘
```

## Installation

### Prerequisites
- Go 1.25 or later
- Protocol Buffers compiler (`protoc`)
- systemd with journal support
- Root privileges (for accessing system journal)

### Dependencies
- **gRPC**: `google.golang.org/grpc` - gRPC framework
- **Protobuf**: `google.golang.org/protobuf` - Protocol Buffers
- **WebSocket**: `github.com/coder/websocket` - WebSocket implementation
- **systemd**: `github.com/coreos/go-systemd/v22` - systemd integration

### Build from Source

```bash
# Clone the repository
git clone <repository-url>
cd go-journalctl

# Install dependencies
make deps

# Generate protobuf code and build binaries
make build
```

## Usage

### Starting the Servers

```bash
# Start the gRPC server (requires sudo for system journal access)
sudo make server

# Or run directly
sudo ./bin/gojournalctl-server --addr localhost --port 8080
```

## gRPC API

### Service Definition

```protobuf
service JournalctlService {
    rpc Show(ShowRequest) returns (stream JournalEntry);
    rpc ListBoots(ListBootsRequest) returns (stream BootEntry);
    rpc ListFieldNames(ListFieldNamesRequest) returns (ListFieldNamesResponse);
    rpc ListFields(ListFieldsRequest) returns (stream FieldValue);
    rpc DiskUsage(DiskUsageRequest) returns (DiskUsageResponse);
    rpc Sync(SyncRequest) returns (SyncResponse);
    rpc Flush(FlushRequest) returns (FlushResponse);
    // ... additional methods
}
```

### Example Usage with grpcurl

```bash
# List available methods
grpcurl -plaintext localhost:8080 list

# Show recent entries
grpcurl -plaintext -d '{"args":{"lines":5}}' \
  localhost:8080 journalctl.JournalctlService/Show

# List boots
grpcurl -plaintext -d '{"args":{}}' \
  localhost:8080 journalctl.JournalctlService/ListBoots
```

## Configuration

### Server Options

```bash
./bin/gojournalctl-server \
  --addr 0.0.0.0 \      # Server address (default: localhost)
  --port 8080          # Server port (default: 8080)
```


## Supported journalctl Arguments

### Source Options
- `--system` - Show system journal
- `--user` - Show user journal  
- `-M, --machine=CONTAINER` - Operate on container
- `-m, --merge` - Show entries from all journals
- `-D, --directory=PATH` - Show journal files from directory
- `-i, --file=PATH` - Show journal file
- `--root=PATH` - Alternate filesystem root
- `--namespace=NAMESPACE` - Show specific namespace

### Filtering Options
- `-S, --since=DATE` - Show entries not older than date
- `-U, --until=DATE` - Show entries not newer than date
- `-c, --cursor=CURSOR` - Show entries starting at cursor
- `--after-cursor=CURSOR` - Show entries after cursor
- `-b, --boot[=ID]` - Show current or specified boot
- `-u, --unit=UNIT` - Show logs from unit
- `--user-unit=UNIT` - Show logs from user unit
- `-t, --identifier=STRING` - Show entries with syslog identifier
- `-p, --priority=RANGE` - Show entries within priority range
- `--facility=FACILITY` - Show entries with facilities
- `-g, --grep=PATTERN` - Show entries matching pattern
- `-k, --dmesg` - Show kernel message log

### Output Control Options
- `-o, --output=STRING` - Change journal output mode
- `-n, --lines[=INTEGER]` - Number of journal entries to show
- `-r, --reverse` - Show newest entries first
- `--show-cursor` - Print cursor after entries
- `--utc` - Express time in UTC
- `-x, --catalog` - Add message explanations
- `--no-hostname` - Suppress hostname field
- `-a, --all` - Show all fields
- `-f, --follow` - Follow the journal
- `-q, --quiet` - Do not show info messages

## Development

### Project Structure

```
go-journalctl/
├── proto/                  # Protocol buffer definitions
│   ├── journalctl.proto   # gRPC service definition
│   └── *.pb.go           # Generated Go code
├── server/                # gRPC server implementation
│   └── server.go         # Main server logic
├── cmd/                   # Command parsing utilities
│   └── parser.go         # journalctl argument parser
├── main.go               # Server entry point
├── Makefile              # Build automation
└── README.md             # This file
```

### Building and Testing

```bash
# Generate protobuf code
make proto

# Build binaries
make build

# Format code
make fmt

# Run linter
make lint

```

## Performance Considerations

- **Streaming**: Large result sets use streaming to avoid memory issues
- **Filtering**: Server-side filtering reduces network traffic
- **Indexing**: Leverages systemd journal's built-in indexing
- **Caching**: Consider implementing response caching for repeated queries

## Security Considerations

- **Root Access**: Server requires root privileges to read system journal
- **Network Security**: Use TLS in production environments
- **Access Control**: Implement authentication/authorization as needed
- **Resource Limits**: Consider implementing rate limiting and timeouts

## Limitations

- Some advanced journalctl features are not yet implemented
- Requires systemd environment (Linux only)
- Performance may vary with very large journal files

## License

This project is licensed under the MIT License - see the LICENSE file for details.

## Acknowledgments

- [systemd project](https://systemd.io/) for the journal implementation
- [go-systemd](https://github.com/coreos/go-systemd) for Go bindings
- [gRPC](https://grpc.io/) for the communication framework
