package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	pb "gojournalctl/proto"

	"google.golang.org/protobuf/types/known/timestamppb"
)

// ParseJournalctlArgs parses command line arguments into JournalctlArgs
func ParseJournalctlArgs(args []string) (*pb.JournalctlArgs, error) {
	pbArgs := &pb.JournalctlArgs{}

	i := 0
	for i < len(args) {
		arg := args[i]

		switch {
		// Source options
		case arg == "--system":
			pbArgs.System = true
		case arg == "--user":
			pbArgs.User = true
		case arg == "-m" || arg == "--merge":
			pbArgs.Merge = true
		case arg == "-M" || strings.HasPrefix(arg, "--machine="):
			machine, err := getArgValue(arg, args, &i, "--machine")
			if err != nil {
				return nil, err
			}
			pbArgs.Machine = machine
		case arg == "-D" || strings.HasPrefix(arg, "--directory="):
			directory, err := getArgValue(arg, args, &i, "--directory")
			if err != nil {
				return nil, err
			}
			pbArgs.Directory = directory
		case arg == "-i" || strings.HasPrefix(arg, "--file="):
			file, err := getArgValue(arg, args, &i, "--file")
			if err != nil {
				return nil, err
			}
			pbArgs.File = append(pbArgs.File, file)
		case strings.HasPrefix(arg, "--root="):
			root, err := getArgValue(arg, args, &i, "--root")
			if err != nil {
				return nil, err
			}
			pbArgs.Root = root
		case strings.HasPrefix(arg, "--image="):
			image, err := getArgValue(arg, args, &i, "--image")
			if err != nil {
				return nil, err
			}
			pbArgs.Image = image
		case strings.HasPrefix(arg, "--image-policy="):
			policy, err := getArgValue(arg, args, &i, "--image-policy")
			if err != nil {
				return nil, err
			}
			pbArgs.ImagePolicy = policy
		case strings.HasPrefix(arg, "--namespace="):
			namespace, err := getArgValue(arg, args, &i, "--namespace")
			if err != nil {
				return nil, err
			}
			pbArgs.Namespace = namespace

		// Filtering options
		case arg == "-S" || strings.HasPrefix(arg, "--since="):
			since, err := getArgValue(arg, args, &i, "--since")
			if err != nil {
				return nil, err
			}
			timestamp, err := parseTimestamp(since)
			if err != nil {
				return nil, fmt.Errorf("invalid --since timestamp: %v", err)
			}
			pbArgs.Since = timestamppb.New(timestamp)
		case arg == "-U" || strings.HasPrefix(arg, "--until="):
			until, err := getArgValue(arg, args, &i, "--until")
			if err != nil {
				return nil, err
			}
			timestamp, err := parseTimestamp(until)
			if err != nil {
				return nil, fmt.Errorf("invalid --until timestamp: %v", err)
			}
			pbArgs.Until = timestamppb.New(timestamp)
		case arg == "-c" || strings.HasPrefix(arg, "--cursor="):
			cursor, err := getArgValue(arg, args, &i, "--cursor")
			if err != nil {
				return nil, err
			}
			pbArgs.Cursor = cursor
		case strings.HasPrefix(arg, "--after-cursor="):
			afterCursor, err := getArgValue(arg, args, &i, "--after-cursor")
			if err != nil {
				return nil, err
			}
			pbArgs.AfterCursor = afterCursor
		case strings.HasPrefix(arg, "--cursor-file="):
			cursorFile, err := getArgValue(arg, args, &i, "--cursor-file")
			if err != nil {
				return nil, err
			}
			pbArgs.CursorFile = cursorFile
		case arg == "-b" || strings.HasPrefix(arg, "--boot"):
			if strings.Contains(arg, "=") {
				boot, err := getArgValue(arg, args, &i, "--boot")
				if err != nil {
					return nil, err
				}
				pbArgs.Boot = boot
			} else {
				pbArgs.Boot = "0" // Current boot
			}
		case arg == "-u" || strings.HasPrefix(arg, "--unit="):
			unit, err := getArgValue(arg, args, &i, "--unit")
			if err != nil {
				return nil, err
			}
			pbArgs.Unit = append(pbArgs.Unit, unit)
		case strings.HasPrefix(arg, "--user-unit="):
			userUnit, err := getArgValue(arg, args, &i, "--user-unit")
			if err != nil {
				return nil, err
			}
			pbArgs.UserUnit = append(pbArgs.UserUnit, userUnit)
		case strings.HasPrefix(arg, "--invocation="):
			invocation, err := getArgValue(arg, args, &i, "--invocation")
			if err != nil {
				return nil, err
			}
			pbArgs.Invocation = invocation
		case arg == "-I":
			pbArgs.LatestInvocation = true
		case arg == "-t" || strings.HasPrefix(arg, "--identifier="):
			identifier, err := getArgValue(arg, args, &i, "--identifier")
			if err != nil {
				return nil, err
			}
			pbArgs.Identifier = append(pbArgs.Identifier, identifier)
		case arg == "-T" || strings.HasPrefix(arg, "--exclude-identifier="):
			excludeIdentifier, err := getArgValue(arg, args, &i, "--exclude-identifier")
			if err != nil {
				return nil, err
			}
			pbArgs.ExcludeIdentifier = append(pbArgs.ExcludeIdentifier, excludeIdentifier)
		case arg == "-p" || strings.HasPrefix(arg, "--priority="):
			priority, err := getArgValue(arg, args, &i, "--priority")
			if err != nil {
				return nil, err
			}
			pbArgs.Priority = priority
		case strings.HasPrefix(arg, "--facility="):
			facility, err := getArgValue(arg, args, &i, "--facility")
			if err != nil {
				return nil, err
			}
			pbArgs.Facility = append(pbArgs.Facility, facility)
		case arg == "-g" || strings.HasPrefix(arg, "--grep="):
			grep, err := getArgValue(arg, args, &i, "--grep")
			if err != nil {
				return nil, err
			}
			pbArgs.Grep = grep
		case strings.HasPrefix(arg, "--case-sensitive"):
			if strings.Contains(arg, "=") {
				caseSensitive, err := getArgValue(arg, args, &i, "--case-sensitive")
				if err != nil {
					return nil, err
				}
				pbArgs.CaseSensitive = parseBool(caseSensitive)
			} else {
				pbArgs.CaseSensitive = true
			}
		case arg == "-k" || arg == "--dmesg":
			pbArgs.Dmesg = true

		// Output control options
		case arg == "-o" || strings.HasPrefix(arg, "--output="):
			output, err := getArgValue(arg, args, &i, "--output")
			if err != nil {
				return nil, err
			}
			pbArgs.Output = output
		case strings.HasPrefix(arg, "--output-fields="):
			outputFields, err := getArgValue(arg, args, &i, "--output-fields")
			if err != nil {
				return nil, err
			}
			pbArgs.OutputFields = strings.Split(outputFields, ",")
		case arg == "-n" || strings.HasPrefix(arg, "--lines"):
			var lines string
			var err error
			if strings.Contains(arg, "=") {
				lines, err = getArgValue(arg, args, &i, "--lines")
			} else if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				lines = args[i]
			} else {
				lines = "10" // default
			}
			if err != nil {
				return nil, err
			}

			if strings.HasPrefix(lines, "+") {
				pbArgs.LinesOldest = true
				lines = lines[1:]
			}

			if lines == "all" {
				pbArgs.Lines = -1
			} else {
				linesInt, err := strconv.Atoi(lines)
				if err != nil {
					return nil, fmt.Errorf("invalid --lines value: %v", err)
				}
				pbArgs.Lines = int32(linesInt)
			}
		case arg == "-r" || arg == "--reverse":
			pbArgs.Reverse = true
		case arg == "--show-cursor":
			pbArgs.ShowCursor = true
		case arg == "--utc":
			pbArgs.Utc = true
		case arg == "-x" || arg == "--catalog":
			pbArgs.Catalog = true
		case arg == "--no-hostname":
			pbArgs.NoHostname = true
		case arg == "--no-full":
			pbArgs.NoFull = true
		case arg == "-a" || arg == "--all":
			pbArgs.All = true
		case arg == "-f" || arg == "--follow":
			pbArgs.Follow = true
		case arg == "--no-tail":
			pbArgs.NoTail = true
		case arg == "--truncate-newline":
			pbArgs.TruncateNewline = true
		case arg == "-q" || arg == "--quiet":
			pbArgs.Quiet = true
		case strings.HasPrefix(arg, "--synchronize-on-exit="):
			syncOnExit, err := getArgValue(arg, args, &i, "--synchronize-on-exit")
			if err != nil {
				return nil, err
			}
			pbArgs.SynchronizeOnExit = parseBool(syncOnExit)

		// Pager control
		case arg == "--no-pager":
			pbArgs.NoPager = true
		case arg == "-e" || arg == "--pager-end":
			pbArgs.PagerEnd = true

		// FSS options
		case strings.HasPrefix(arg, "--verify-key="):
			verifyKey, err := getArgValue(arg, args, &i, "--verify-key")
			if err != nil {
				return nil, err
			}
			pbArgs.VerifyKey = verifyKey
		case strings.HasPrefix(arg, "--interval="):
			interval, err := getArgValue(arg, args, &i, "--interval")
			if err != nil {
				return nil, err
			}
			pbArgs.Interval = interval
		case arg == "--force":
			pbArgs.Force = true

		// If it doesn't start with -, it's a match pattern
		default:
			if !strings.HasPrefix(arg, "-") {
				pbArgs.Matches = append(pbArgs.Matches, arg)
			}
		}

		i++
	}

	return pbArgs, nil
}

// getArgValue extracts argument value from either --key=value or --key value format
func getArgValue(arg string, args []string, i *int, prefix string) (string, error) {
	if strings.Contains(arg, "=") {
		parts := strings.SplitN(arg, "=", 2)
		if len(parts) != 2 {
			return "", fmt.Errorf("invalid argument format: %s", arg)
		}
		return parts[1], nil
	}

	// Look for value in next argument
	if *i+1 >= len(args) {
		return "", fmt.Errorf("missing value for %s", prefix)
	}

	*i++
	return args[*i], nil
}

// parseTimestamp parses various timestamp formats
func parseTimestamp(s string) (time.Time, error) {
	// Try different timestamp formats
	formats := []string{
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04:05Z",
		"2006-01-02T15:04:05-07:00",
		"2006-01-02 15:04",
		"2006-01-02",
		"15:04:05",
		"15:04",
	}

	for _, format := range formats {
		if t, err := time.Parse(format, s); err == nil {
			return t, nil
		}
	}

	// Try relative timestamps
	if strings.HasSuffix(s, " ago") {
		// Parse relative time like "1 hour ago", "30 minutes ago"
		return parseRelativeTime(s)
	}

	// Try keywords
	switch strings.ToLower(s) {
	case "today":
		now := time.Now()
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), nil
	case "yesterday":
		now := time.Now().AddDate(0, 0, -1)
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), nil
	case "now":
		return time.Now(), nil
	}

	return time.Time{}, fmt.Errorf("unable to parse timestamp: %s", s)
}

// parseRelativeTime parses relative time strings like "1 hour ago"
func parseRelativeTime(s string) (time.Time, error) {
	s = strings.TrimSuffix(s, " ago")
	parts := strings.Fields(s)
	if len(parts) != 2 {
		return time.Time{}, fmt.Errorf("invalid relative time format: %s", s)
	}

	value, err := strconv.Atoi(parts[0])
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid relative time value: %s", parts[0])
	}

	unit := strings.ToLower(parts[1])
	unit = strings.TrimSuffix(unit, "s") // Remove plural 's'

	var duration time.Duration
	switch unit {
	case "second", "sec":
		duration = time.Duration(value) * time.Second
	case "minute", "min":
		duration = time.Duration(value) * time.Minute
	case "hour", "hr":
		duration = time.Duration(value) * time.Hour
	case "day":
		duration = time.Duration(value) * 24 * time.Hour
	case "week":
		duration = time.Duration(value) * 7 * 24 * time.Hour
	case "month":
		duration = time.Duration(value) * 30 * 24 * time.Hour // Approximate
	case "year":
		duration = time.Duration(value) * 365 * 24 * time.Hour // Approximate
	default:
		return time.Time{}, fmt.Errorf("unknown time unit: %s", unit)
	}

	return time.Now().Add(-duration), nil
}

// parseBool parses boolean strings
func parseBool(s string) bool {
	switch strings.ToLower(s) {
	case "true", "yes", "1", "on":
		return true
	default:
		return false
	}
}
