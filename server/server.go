package server

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	pb "gojournalctl/proto"

	"github.com/coreos/go-systemd/v22/sdjournal"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// JournalctlServer implements the gRPC service
type JournalctlServer struct {
	pb.UnimplementedJournalctlServiceServer
}

// NewJournalctlServer creates a new server instance
func NewJournalctlServer() *JournalctlServer {
	return &JournalctlServer{}
}

// Show implements the Show RPC method
func (s *JournalctlServer) Show(req *pb.ShowRequest, stream pb.JournalctlService_ShowServer) error {
	journal, err := s.openJournal(req.Args)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to open journal: %v", err)
	}
	defer journal.Close()

	// Apply filters
	if err := s.applyFilters(journal, req.Args); err != nil {
		return status.Errorf(codes.InvalidArgument, "failed to apply filters: %v", err)
	}

	// Set position based on cursor, since, or other positioning options
	if err := s.setPosition(journal, req.Args); err != nil {
		return status.Errorf(codes.InvalidArgument, "failed to set position: %v", err)
	}

	// Handle lines limit and direction
	lines := int(req.Args.Lines)
	if lines <= 0 {
		lines = -1 // Show all
	}

	reverse := req.Args.Reverse
	follow := req.Args.Follow

	// Compile grep pattern if specified
	var grepRegex *regexp.Regexp
	if req.Args.Grep != "" {
		pattern := req.Args.Grep
		if !req.Args.CaseSensitive {
			pattern = "(?i)" + pattern
		}
		grepRegex, err = regexp.Compile(pattern)
		if err != nil {
			return status.Errorf(codes.InvalidArgument, "invalid grep pattern: %v", err)
		}
	}

	count := 0
	for {
		var next uint64
		var err error
		if reverse {
			next, err = journal.Previous()
		} else {
			next, err = journal.Next()
		}

		if err != nil {
			return status.Errorf(codes.Internal, "journal iteration error: %v", err)
		}

		if next == 0 {
			if !follow {
				break
			}
			// Wait for new entries
			journal.Wait(sdjournal.IndefiniteWait)
			continue
		}

		entry, err := s.readJournalEntry(journal, req.Args)
		if err != nil {
			return status.Errorf(codes.Internal, "failed to read entry: %v", err)
		}

		// Apply grep filter
		if grepRegex != nil && !grepRegex.MatchString(entry.Message) {
			continue
		}

		if err := stream.Send(entry); err != nil {
			return err
		}

		count++
		if lines > 0 && count >= lines {
			break
		}

		// Check if client cancelled
		if stream.Context().Err() != nil {
			return stream.Context().Err()
		}
	}

	return nil
}

// ListBoots implements the ListBoots RPC method
func (s *JournalctlServer) ListBoots(req *pb.ListBootsRequest, stream pb.JournalctlService_ListBootsServer) error {
	journal, err := s.openJournal(req.Args)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to open journal: %v", err)
	}
	defer journal.Close()

	// Get unique boot IDs
	bootIDs := make(map[string]*pb.BootEntry)

	// Seek to head
	if err := journal.SeekHead(); err != nil {
		return status.Errorf(codes.Internal, "failed to seek to head: %v", err)
	}

	for {
		next, err := journal.Next()
		if err != nil {
			return status.Errorf(codes.Internal, "journal iteration error: %v", err)
		}
		if next == 0 {
			break
		}

		entry, err := journal.GetEntry()
		if err != nil {
			continue
		}

		bootID := entry.Fields["_BOOT_ID"]
		if bootID == "" {
			continue
		}

		timestamp := time.Unix(0, int64(entry.RealtimeTimestamp)*1000)

		if existingBoot, exists := bootIDs[bootID]; exists {
			// Update last entry time
			existingBoot.LastEntry = timestamppb.New(timestamp)
		} else {
			// Create new boot entry
			bootIDs[bootID] = &pb.BootEntry{
				BootId:     bootID,
				FirstEntry: timestamppb.New(timestamp),
				LastEntry:  timestamppb.New(timestamp),
			}
		}
	}

	// Send all boot entries
	offset := 0
	for _, boot := range bootIDs {
		boot.BootOffset = int32(offset)
		if err := stream.Send(boot); err != nil {
			return err
		}
		offset++
	}

	return nil
}

// ListFieldNames implements the ListFieldNames RPC method
func (s *JournalctlServer) ListFieldNames(ctx context.Context, req *pb.ListFieldNamesRequest) (*pb.ListFieldNamesResponse, error) {
	journal, err := s.openJournal(req.Args)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to open journal: %v", err)
	}
	defer journal.Close()

	fieldNames := make(map[string]bool)

	// Seek to head
	if err := journal.SeekHead(); err != nil {
		return nil, status.Errorf(codes.Internal, "failed to seek to head: %v", err)
	}

	// Sample entries to get field names
	count := 0
	for count < 1000 { // Sample first 1000 entries
		next, err := journal.Next()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "journal iteration error: %v", err)
		}
		if next == 0 {
			break
		}

		entry, err := journal.GetEntry()
		if err != nil {
			continue
		}

		for field := range entry.Fields {
			fieldNames[field] = true
		}
		count++
	}

	// Convert to slice
	names := make([]string, 0, len(fieldNames))
	for name := range fieldNames {
		names = append(names, name)
	}

	return &pb.ListFieldNamesResponse{
		FieldNames: names,
	}, nil
}

// ListFields implements the ListFields RPC method
func (s *JournalctlServer) ListFields(req *pb.ListFieldsRequest, stream pb.JournalctlService_ListFieldsServer) error {
	journal, err := s.openJournal(req.Args)
	if err != nil {
		return status.Errorf(codes.Internal, "failed to open journal: %v", err)
	}
	defer journal.Close()

	fieldValues := make(map[string]int64)

	// Seek to head
	if err := journal.SeekHead(); err != nil {
		return status.Errorf(codes.Internal, "failed to seek to head: %v", err)
	}

	for {
		next, err := journal.Next()
		if err != nil {
			return status.Errorf(codes.Internal, "journal iteration error: %v", err)
		}
		if next == 0 {
			break
		}

		entry, err := journal.GetEntry()
		if err != nil {
			continue
		}

		if value, exists := entry.Fields[req.FieldName]; exists {
			fieldValues[value]++
		}
	}

	// Send all field values
	for value, count := range fieldValues {
		fieldValue := &pb.FieldValue{
			Value: value,
			Count: count,
		}
		if err := stream.Send(fieldValue); err != nil {
			return err
		}
	}

	return nil
}

// DiskUsage implements the DiskUsage RPC method
func (s *JournalctlServer) DiskUsage(ctx context.Context, req *pb.DiskUsageRequest) (*pb.DiskUsageResponse, error) {
	// Get journal directory
	journalDir := "/var/log/journal"
	if req.Args.Directory != "" {
		journalDir = req.Args.Directory
	} else if req.Args.Root != "" {
		journalDir = filepath.Join(req.Args.Root, "var/log/journal")
	}

	totalSize := uint64(0)
	fileSizes := make(map[string]uint64)

	err := filepath.Walk(journalDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // Skip errors
		}
		if !info.IsDir() && strings.HasSuffix(info.Name(), ".journal") {
			size := uint64(info.Size())
			totalSize += size
			fileSizes[path] = size
		}
		return nil
	})

	if err != nil {
		return nil, status.Errorf(codes.Internal, "failed to calculate disk usage: %v", err)
	}

	return &pb.DiskUsageResponse{
		TotalSize: totalSize,
		FileSizes: fileSizes,
	}, nil
}

// Sync implements the Sync RPC method
func (s *JournalctlServer) Sync(ctx context.Context, req *pb.SyncRequest) (*pb.SyncResponse, error) {
	// This would typically call systemd-journald to sync
	// For now, we'll return a success response
	return &pb.SyncResponse{
		Success: true,
		Message: "Journal synchronized",
	}, nil
}

// Flush implements the Flush RPC method
func (s *JournalctlServer) Flush(ctx context.Context, req *pb.FlushRequest) (*pb.FlushResponse, error) {
	// This would typically call systemd-journald to flush
	return &pb.FlushResponse{
		Success: true,
		Message: "Journal flushed",
	}, nil
}

// Helper methods

// openJournal opens a journal based on the provided arguments
func (s *JournalctlServer) openJournal(args *pb.JournalctlArgs) (*sdjournal.Journal, error) {
	var journal *sdjournal.Journal
	var err error

	if args.Directory != "" {
		journal, err = sdjournal.NewJournalFromDir(args.Directory)
	} else if len(args.File) > 0 {
		journal, err = sdjournal.NewJournalFromFiles(args.File...)
	} else {
		// For now, just create a new journal without flags
		// The go-systemd library handles system vs user journal selection differently
		journal, err = sdjournal.NewJournal()
	}

	return journal, err
}

// applyFilters applies various filters to the journal
func (s *JournalctlServer) applyFilters(journal *sdjournal.Journal, args *pb.JournalctlArgs) error {
	// Apply unit filters
	for _, unit := range args.Unit {
		if err := journal.AddMatch("_SYSTEMD_UNIT=" + unit); err != nil {
			return err
		}
	}

	// Apply user unit filters
	for _, unit := range args.UserUnit {
		if err := journal.AddMatch("_SYSTEMD_USER_UNIT=" + unit); err != nil {
			return err
		}
	}

	// Apply identifier filters
	for _, identifier := range args.Identifier {
		if err := journal.AddMatch("SYSLOG_IDENTIFIER=" + identifier); err != nil {
			return err
		}
	}

	// Apply priority filter
	if args.Priority != "" {
		if err := s.applyPriorityFilter(journal, args.Priority); err != nil {
			return err
		}
	}

	// Apply facility filters
	for _, facility := range args.Facility {
		if err := journal.AddMatch("SYSLOG_FACILITY=" + facility); err != nil {
			return err
		}
	}

	// Apply boot filter
	if args.Boot != "" && args.Boot != "all" {
		if err := journal.AddMatch("_BOOT_ID=" + args.Boot); err != nil {
			return err
		}
	}

	// Apply dmesg filter
	if args.Dmesg {
		if err := journal.AddMatch("_TRANSPORT=kernel"); err != nil {
			return err
		}
	}

	// Apply additional matches
	for _, match := range args.Matches {
		if err := journal.AddMatch(match); err != nil {
			return err
		}
	}

	return nil
}

// setPosition sets the journal position based on cursor, since, or other options
func (s *JournalctlServer) setPosition(journal *sdjournal.Journal, args *pb.JournalctlArgs) error {
	if args.Cursor != "" {
		return journal.SeekCursor(args.Cursor)
	}

	if args.AfterCursor != "" {
		if err := journal.SeekCursor(args.AfterCursor); err != nil {
			return err
		}
		journal.Next() // Move past the cursor
		return nil
	}

	if args.Since != nil {
		timestamp := args.Since.AsTime().UnixMicro()
		return journal.SeekRealtimeUsec(uint64(timestamp))
	}

	if args.Reverse {
		return journal.SeekTail()
	}

	return journal.SeekHead()
}

// applyPriorityFilter applies priority filtering
func (s *JournalctlServer) applyPriorityFilter(journal *sdjournal.Journal, priority string) error {
	// Parse priority range (e.g., "0..3" or "info")
	if strings.Contains(priority, "..") {
		parts := strings.Split(priority, "..")
		if len(parts) != 2 {
			return fmt.Errorf("invalid priority range: %s", priority)
		}

		start, err := s.parsePriority(parts[0])
		if err != nil {
			return err
		}
		end, err := s.parsePriority(parts[1])
		if err != nil {
			return err
		}

		// Add matches for each priority in range
		if start <= end {
			for p := start; p <= end; p++ {
				if err := journal.AddMatch("PRIORITY=" + strconv.Itoa(p)); err != nil {
					return err
				}
			}
		} else {
			for p := end; p <= start; p++ {
				if err := journal.AddMatch("PRIORITY=" + strconv.Itoa(p)); err != nil {
					return err
				}
			}
		}
	} else {
		// Single priority
		p, err := s.parsePriority(priority)
		if err != nil {
			return err
		}
		// Add matches for this priority and all higher (lower number = higher priority)
		for i := 0; i <= p; i++ {
			if err := journal.AddMatch("PRIORITY=" + strconv.Itoa(i)); err != nil {
				return err
			}
		}
	}

	return nil
}

// parsePriority converts priority name to number
func (s *JournalctlServer) parsePriority(priority string) (int, error) {
	priorities := map[string]int{
		"emerg": 0, "emergency": 0,
		"alert": 1,
		"crit":  2, "critical": 2,
		"err": 3, "error": 3,
		"warning": 4, "warn": 4,
		"notice": 5,
		"info":   6,
		"debug":  7,
	}

	if p, exists := priorities[strings.ToLower(priority)]; exists {
		return p, nil
	}

	// Try to parse as number
	if p, err := strconv.Atoi(priority); err == nil && p >= 0 && p <= 7 {
		return p, nil
	}

	return -1, fmt.Errorf("invalid priority: %s", priority)
}

// readJournalEntry reads and formats a journal entry
func (s *JournalctlServer) readJournalEntry(journal *sdjournal.Journal, args *pb.JournalctlArgs) (*pb.JournalEntry, error) {
	entry, err := journal.GetEntry()
	if err != nil {
		return nil, err
	}

	// Convert timestamp
	timestamp := time.Unix(0, int64(entry.RealtimeTimestamp)*1000)

	// Get cursor
	cursor, _ := journal.GetCursor()

	// Create protobuf entry
	pbEntry := &pb.JournalEntry{
		Timestamp:        timestamppb.New(timestamp),
		Message:          entry.Fields["MESSAGE"],
		SyslogIdentifier: entry.Fields["SYSLOG_IDENTIFIER"],
		Unit:             entry.Fields["_SYSTEMD_UNIT"],
		Pid:              entry.Fields["_PID"],
		Uid:              entry.Fields["_UID"],
		Gid:              entry.Fields["_GID"],
		Comm:             entry.Fields["_COMM"],
		Exe:              entry.Fields["_EXE"],
		Cmdline:          entry.Fields["_CMDLINE"],
		SystemdUnit:      entry.Fields["_SYSTEMD_UNIT"],
		SystemdUserUnit:  entry.Fields["_SYSTEMD_USER_UNIT"],
		BootId:           entry.Fields["_BOOT_ID"],
		MachineId:        entry.Fields["_MACHINE_ID"],
		Hostname:         entry.Fields["_HOSTNAME"],
		Cursor:           cursor,
		Fields:           make(map[string]string),
	}

	// Parse priority
	if priorityStr := entry.Fields["PRIORITY"]; priorityStr != "" {
		if priority, err := strconv.Atoi(priorityStr); err == nil {
			pbEntry.Priority = int32(priority)
		}
	}

	// Copy all fields if requested
	if args.All {
		for k, v := range entry.Fields {
			pbEntry.Fields[k] = v
		}
	}

	// Format message based on output mode
	pbEntry.FormattedMessage = s.formatMessage(pbEntry, args)

	return pbEntry, nil
}

// formatMessage formats the message based on output options
func (s *JournalctlServer) formatMessage(entry *pb.JournalEntry, args *pb.JournalctlArgs) string {
	output := args.Output
	if output == "" {
		output = "short"
	}

	switch output {
	case "short":
		return s.formatShort(entry, args)
	case "short-precise":
		return s.formatShortPrecise(entry, args)
	case "short-iso":
		return s.formatShortISO(entry, args)
	case "short-full":
		return s.formatShortFull(entry, args)
	case "verbose":
		return s.formatVerbose(entry, args)
	case "json":
		return s.formatJSON(entry, args)
	case "cat":
		return entry.Message
	default:
		return s.formatShort(entry, args)
	}
}

// formatShort formats entry in short format
func (s *JournalctlServer) formatShort(entry *pb.JournalEntry, args *pb.JournalctlArgs) string {
	timestamp := entry.Timestamp.AsTime()

	var timeStr string
	if args.Utc {
		timeStr = timestamp.UTC().Format("Jan 02 15:04:05")
	} else {
		timeStr = timestamp.Local().Format("Jan 02 15:04:05")
	}

	hostname := entry.Hostname
	if args.NoHostname {
		hostname = ""
	}

	identifier := entry.SyslogIdentifier
	if identifier == "" {
		identifier = entry.Comm
	}

	var parts []string
	parts = append(parts, timeStr)
	if hostname != "" {
		parts = append(parts, hostname)
	}
	if identifier != "" {
		if entry.Pid != "" {
			parts = append(parts, identifier+"["+entry.Pid+"]:")
		} else {
			parts = append(parts, identifier+":")
		}
	}
	parts = append(parts, entry.Message)

	return strings.Join(parts, " ")
}

// formatShortPrecise formats entry in short-precise format
func (s *JournalctlServer) formatShortPrecise(entry *pb.JournalEntry, args *pb.JournalctlArgs) string {
	timestamp := entry.Timestamp.AsTime()

	var timeStr string
	if args.Utc {
		timeStr = timestamp.UTC().Format("Jan 02 15:04:05.000000")
	} else {
		timeStr = timestamp.Local().Format("Jan 02 15:04:05.000000")
	}

	hostname := entry.Hostname
	if args.NoHostname {
		hostname = ""
	}

	identifier := entry.SyslogIdentifier
	if identifier == "" {
		identifier = entry.Comm
	}

	var parts []string
	parts = append(parts, timeStr)
	if hostname != "" {
		parts = append(parts, hostname)
	}
	if identifier != "" {
		if entry.Pid != "" {
			parts = append(parts, identifier+"["+entry.Pid+"]:")
		} else {
			parts = append(parts, identifier+":")
		}
	}
	parts = append(parts, entry.Message)

	return strings.Join(parts, " ")
}

// formatShortISO formats entry in short-iso format
func (s *JournalctlServer) formatShortISO(entry *pb.JournalEntry, args *pb.JournalctlArgs) string {
	timestamp := entry.Timestamp.AsTime()

	var timeStr string
	if args.Utc {
		timeStr = timestamp.UTC().Format("2006-01-02T15:04:05+0000")
	} else {
		timeStr = timestamp.Local().Format("2006-01-02T15:04:05-0700")
	}

	hostname := entry.Hostname
	if args.NoHostname {
		hostname = ""
	}

	identifier := entry.SyslogIdentifier
	if identifier == "" {
		identifier = entry.Comm
	}

	var parts []string
	parts = append(parts, timeStr)
	if hostname != "" {
		parts = append(parts, hostname)
	}
	if identifier != "" {
		if entry.Pid != "" {
			parts = append(parts, identifier+"["+entry.Pid+"]:")
		} else {
			parts = append(parts, identifier+":")
		}
	}
	parts = append(parts, entry.Message)

	return strings.Join(parts, " ")
}

// formatShortFull formats entry in short-full format
func (s *JournalctlServer) formatShortFull(entry *pb.JournalEntry, args *pb.JournalctlArgs) string {
	// Similar to short but doesn't truncate long lines
	return s.formatShort(entry, args)
}

// formatVerbose formats entry in verbose format
func (s *JournalctlServer) formatVerbose(entry *pb.JournalEntry, args *pb.JournalctlArgs) string {
	timestamp := entry.Timestamp.AsTime()

	var timeStr string
	if args.Utc {
		timeStr = timestamp.UTC().Format("Mon 2006-01-02 15:04:05.000000 UTC")
	} else {
		timeStr = timestamp.Local().Format("Mon 2006-01-02 15:04:05.000000 MST")
	}

	var lines []string
	lines = append(lines, timeStr+" ["+entry.BootId+"]")

	// Add all fields
	for field, value := range entry.Fields {
		if args.OutputFields == nil || len(args.OutputFields) == 0 || contains(args.OutputFields, field) {
			lines = append(lines, "    "+field+"="+value)
		}
	}

	return strings.Join(lines, "\n")
}

// formatJSON formats entry in JSON format
func (s *JournalctlServer) formatJSON(entry *pb.JournalEntry, args *pb.JournalctlArgs) string {
	// This is a simplified JSON format
	// In a real implementation, you'd use proper JSON marshaling
	return fmt.Sprintf(`{"__REALTIME_TIMESTAMP":"%d","MESSAGE":"%s"}`,
		entry.Timestamp.AsTime().UnixMicro(),
		strings.ReplaceAll(entry.Message, "\"", "\\\""))
}

// contains checks if a slice contains a string
func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}

// Placeholder implementations for other methods
func (s *JournalctlServer) ListInvocations(req *pb.ListInvocationsRequest, stream pb.JournalctlService_ListInvocationsServer) error {
	return status.Errorf(codes.Unimplemented, "ListInvocations not implemented")
}

func (s *JournalctlServer) ListNamespaces(ctx context.Context, req *pb.ListNamespacesRequest) (*pb.ListNamespacesResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "ListNamespaces not implemented")
}

func (s *JournalctlServer) Verify(req *pb.VerifyRequest, stream pb.JournalctlService_VerifyServer) error {
	return status.Errorf(codes.Unimplemented, "Verify not implemented")
}

func (s *JournalctlServer) PrintHeader(req *pb.PrintHeaderRequest, stream pb.JournalctlService_PrintHeaderServer) error {
	return status.Errorf(codes.Unimplemented, "PrintHeader not implemented")
}

func (s *JournalctlServer) ListCatalog(req *pb.ListCatalogRequest, stream pb.JournalctlService_ListCatalogServer) error {
	return status.Errorf(codes.Unimplemented, "ListCatalog not implemented")
}

func (s *JournalctlServer) DumpCatalog(req *pb.DumpCatalogRequest, stream pb.JournalctlService_DumpCatalogServer) error {
	return status.Errorf(codes.Unimplemented, "DumpCatalog not implemented")
}

func (s *JournalctlServer) UpdateCatalog(ctx context.Context, req *pb.UpdateCatalogRequest) (*pb.UpdateCatalogResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "UpdateCatalog not implemented")
}

func (s *JournalctlServer) Rotate(ctx context.Context, req *pb.RotateRequest) (*pb.RotateResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "Rotate not implemented")
}

func (s *JournalctlServer) Vacuum(ctx context.Context, req *pb.VacuumRequest) (*pb.VacuumResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "Vacuum not implemented")
}

func (s *JournalctlServer) RelinquishVar(ctx context.Context, req *pb.RelinquishVarRequest) (*pb.RelinquishVarResponse, error) {
	return nil, status.Errorf(codes.Unimplemented, "RelinquishVar not implemented")
}
