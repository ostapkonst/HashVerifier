package crash

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Sink writes a crash Event to one destination: stderr, journald, os_log/syslog, or
// Windows Event Log. Failures are reported via the caller; Sinks must not panic
// and are expected to return quickly (the process is about to exit anyway).
type Sink interface {
	// Name identifies the sink in the reporter's log lines.
	Name() string

	// Send writes ev to the destination. A returned error is logged as a warning and
	// the sink stays in the chain — there is no auto-removal or fallback.
	Send(ev Event) error
}

// stderrSink is the always-on fallback that guarantees the user sees the crash
// even when no platform OS log is reachable.
type stderrSink struct {
	r *Reporter
}

func (s *stderrSink) Name() string { return "stderr" }

// Send writes the report to stderr — the user-facing copy, with the goroutine dump
// replaced by a pointer to the OS log and the issue tracker.
func (s *stderrSink) Send(ev Event) error {
	fmt.Fprintln(os.Stderr, s.r.formatMessage(ev, false))

	return nil
}

// formatMessage renders ev as a multi-line block readable in stderr, journald,
// Unified Logging, syslog, and Windows Event Log. includeStack=false
// replaces the goroutine dump with a short footer pointing the reader to the OS
// log and the issue tracker — that is the right shape for user-facing stderr where
// a raw stack is noise; OS-log sinks pass true to keep the captured stack (up to
// 64 KiB; the Windows Event Log truncates it to 31 KiB).
func (r *Reporter) formatMessage(ev Event, includeStack bool) string {
	var b strings.Builder
	b.WriteString("HashVerifier crashed\n\n")

	panicStr := fmt.Sprint(ev.PanicValue)

	b.WriteString("  Time:     " + ev.Time.Format(time.RFC3339) + "\n")
	b.WriteString("  Origin:   " + ev.Origin + "\n")

	if panicStr == "" {
		b.WriteString("  Panic:    <empty>\n")
	} else {
		lines := strings.Split(panicStr, "\n")
		b.WriteString("  Panic:    " + lines[0] + "\n")

		for _, ln := range lines[1:] {
			// Skip blank lines: indented continuation already separates blocks (e.g. gotk3's
			// error text from its closure stack), so a trailing empty line would just add noise.
			if ln == "" {
				continue
			}

			b.WriteString("            " + ln + "\n")
		}
	}

	b.WriteString("  App:      " + ev.App + " " + ev.Version + "\n")
	b.WriteString("  Go:       " + ev.GoVersion + "\n")
	b.WriteString("  OS/Arch:  " + ev.GOOS + "/" + ev.GOARCH + "\n")
	b.WriteString("  PID:      " + strconv.Itoa(ev.PID) + "\n")
	b.WriteString("  Args:     " + strings.Join(truncateArgsForDisplay(ev.Args), " ") + "\n")

	if includeStack {
		b.WriteString("\nStack:\n\n")
		b.Write(ev.Stack)
	} else {
		b.WriteString("\nDetails have been written to the system log.\n")
		b.WriteString("Please report this issue at: " + r.link + "/issues\n")
	}

	// OS log sinks are C-string or D-Bus based: an embedded NUL truncates the entry (or the
	// whole send fails), so render it as an escape instead of losing the rest of the report.
	return strings.ReplaceAll(b.String(), "\x00", `\x00`)
}

func truncateArgsForDisplay(args []string) []string {
	out := make([]string, len(args))
	for i, a := range args {
		if len(a) > 256 {
			// Cut on a rune boundary so the quoted output shows the character
			// instead of an escape for half of it.
			a = a[:utf8Cut(a, 256)]
		}

		// strconv.Quote makes stray control bytes (newline, tab, \xNN) visible so the Args block stays single-line.
		out[i] = strconv.Quote(a)
	}

	return out
}
