// Package base holds shared CLI helpers used by every subcommand: error reporting,
// flag/config loading, runtime coordination.
//
// The data subcommands (generate, verify, hash, discover) validate in the same order before
// they start a run:
//
//  1. clean the positional paths (fs.NewCleanPath);
//  2. validate the input paths with the service validators the GUI also uses;
//  3. read the flags, loading the settings first where the command has settings-backed
//     defaults (verify has none);
//  4. resolve the algorithm (reading --algorithm) or the scan policy;
//  5. validate the output destinations where the command writes one: generate checks the
//     target type and overwrite, hash --export also checks the extension, the algorithm
//     list, line representability, and a source alias; verify and discover have none.
//     Generate resolves the checksum path prefix after this step;
//  6. log the "Starting ..." event and call the service, which re-validates the input and
//     policy for programmatic callers; the overwrite and alias decisions stay in the adapter.
//
// Steps 1-5 finish before the first service call: the earliest failing step decides the error,
// the "Starting ..." event is logged only for a run that passes them, and no output is written
// before step 6. Settings repair warnings may still be emitted at step 3. Steps 2 and 5 call
// the same exported validators and fs guards the GUI uses, so a rule change lands in one place.
package base

import "fmt"

// exitCodesCommon lists the exit codes every command shares; the codes are mapped app-wide in
// exitmap.go and main.go.
const exitCodesCommon = "Exit codes: 0 on success, 1 on any error, 2 on a recovered panic, 130 when canceled"

// ExitCodesHint is the exit-code summary shared by the commands that install a shutdown handler.
const ExitCodesHint = exitCodesCommon + "."

// ConfigExitCodesHint is the exit-code summary for the config subtree, which reports configuration
// problems with 78.
const ConfigExitCodesHint = exitCodesCommon + ", 78 on a configuration error."

// ExitError pairs a process exit code with an optional error. main recovers it from RunE
// via errors.As and exits with the code.
// Silent=true skips zerolog's duplicate "Application failed" line when the caller has
// already written the error to stderr.
type ExitError struct {
	Code   int
	Err    error
	Silent bool
}

func (e *ExitError) Error() string {
	if e.Err == nil {
		return fmt.Sprintf("exit code %d", e.Code)
	}

	return e.Err.Error()
}

// Unwrap exposes the wrapped error so errors.Is and errors.As still reach a sentinel
// carried through the ExitError — the shutdown mapper checks for one after the join.
func (e *ExitError) Unwrap() error {
	return e.Err
}
