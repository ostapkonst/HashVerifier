// Package hash implements the `hashverifier hash` subcommand.
package hash

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lithammer/dedent"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"

	"github.com/ostapkonst/HashVerifier/internal/adapter/cli/base"
	"github.com/ostapkonst/HashVerifier/internal/appmeta"
	"github.com/ostapkonst/HashVerifier/internal/domain/algorithm"
	"github.com/ostapkonst/HashVerifier/internal/domain/checksum"
	"github.com/ostapkonst/HashVerifier/internal/domain/hashfn"
	"github.com/ostapkonst/HashVerifier/internal/domain/walk"
	"github.com/ostapkonst/HashVerifier/internal/platform/errs"
	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
	servicehash "github.com/ostapkonst/HashVerifier/internal/service/hash"
)

func execHash(ctx context.Context, cmd *cobra.Command, args []string) error {
	filePath, err := fs.NewCleanPath(args[0])
	if err != nil {
		return &base.ExitError{Code: 1, Err: err}
	}

	// Validate the source first, per the command validation order in the cli/base package doc:
	// an unavailable file is reported before any flag, setting, or export destination.
	if err := servicehash.ValidateFilePath(filePath); err != nil {
		return &base.ExitError{Code: 1, Err: fmt.Errorf("failed to calculate hash: invalid file path: %w", err)}
	}

	cfgSettings, err := base.LoadAndLog(cmd)
	if err != nil {
		return &base.ExitError{Code: 1, Err: err}
	}

	rawAlgorithms, err := base.FlagStringSliceOrDefault(cmd, "algorithms", cfgSettings.Hash.Algorithms)
	if err != nil {
		return &base.ExitError{Code: 1, Err: err}
	}

	exports, err := base.FlagStringArray(cmd, "export")
	if err != nil {
		return &base.ExitError{Code: 1, Err: err}
	}

	force, err := base.FlagBool(cmd, "force")
	if err != nil {
		return &base.ExitError{Code: 1, Err: err}
	}

	algos, algoStrings, err := base.ParseAlgorithms(rawAlgorithms)
	if err != nil {
		return &base.ExitError{Code: 1, Err: fmt.Errorf("failed to parse --algorithms: %w", err)}
	}

	// Validate every export destination before hashing starts, so a bad extension, an algorithm
	// missing from --algorithms, an unrepresentable name, an aliased source, or an existing file
	// is reported without reading the whole file first.
	preparedExports, err := prepareExports(filePath, exports, algos, force)
	if err != nil {
		return &base.ExitError{Code: 1, Err: err}
	}

	cfg := servicehash.HashConfig{
		FilePath:   filePath,
		Algorithms: algos,
	}

	log.Info().
		Str("path", filePath.String()).
		Strs("algorithms", algoStrings).
		Msg("Starting hashing")

	result, err := servicehash.HashFile(ctx, cfg)
	if err != nil {
		// Cancellation is a user abort only when it is the chain's sole cause; a joined failure must surface
		// as an error (exit 1) instead of being masked as a cancel (exit 130).
		if errs.IsContextDone(err) {
			log.Warn().Msg("Hashing canceled")
			return &base.ExitError{Code: 130, Err: context.Canceled, Silent: true}
		}

		return &base.ExitError{Code: 1, Err: fmt.Errorf("failed to calculate hash: %w", err)}
	}

	for algo, hash := range result.Hashes {
		log.Info().
			Str("algorithm", algo.String()).
			Str("hash", hash).
			Msg("Calculated")
	}

	log.Info().
		Str("path", filePath.String()).
		Int("algorithm_count", len(result.Hashes)).
		Msg("Hashing completed")

	for _, outputPath := range preparedExports {
		select {
		case <-ctx.Done():
			log.Warn().Msg("Hash export canceled")
			return &base.ExitError{Code: 130, Err: context.Canceled, Silent: true}
		default:
		}

		if err := writeChecksumLine(result, filePath, outputPath, force); err != nil {
			return &base.ExitError{Code: 1, Err: err}
		}
	}

	return nil
}

// prepareExports validates and deduplicates the --export destinations before the hash begins;
// the returned paths are the ones whose lines are written after the hash completes.
func prepareExports(source fs.CleanPath, exports []string, algos []algorithm.Algorithm, force bool) ([]fs.CleanPath, error) {
	// An empty algorithm set is reported by HashFile as ErrNoAlgorithms; validating the exports
	// first would blame --algorithms for what is an empty hash.algorithms setting.
	if len(exports) == 0 || len(algos) == 0 {
		return nil, nil
	}

	calculated := make(map[algorithm.Algorithm]struct{}, len(algos))

	for _, algo := range algos {
		calculated[algo] = struct{}{}
	}

	prepared := make([]fs.CleanPath, 0, len(exports))
	seen := make(fs.PathIndex)

	for _, rawPath := range exports {
		path, err := fs.NewCleanPath(rawPath)
		if err != nil {
			return nil, err
		}

		if _, isNew := seen.Index(path); !isNew {
			continue
		}

		algo, err := algorithm.AlgorithmFromExtension(path.String())
		if err != nil {
			return nil, fmt.Errorf("cannot determine algorithm from extension of %s: %w", path.String(), err)
		}

		if _, ok := calculated[algo]; !ok {
			return nil, fmt.Errorf("algorithm %s not calculated; add it to --algorithms", algo.String())
		}

		if _, err := validateExportLine(source, path, algo, force); err != nil {
			return nil, err
		}

		prepared = append(prepared, path)
	}

	return prepared, nil
}

// validateExportLine applies the checks that depend only on the paths and the algorithm, so the
// pre-hash pass and the write share one definition of a safe destination; it returns the path
// to record in the checksum line.
func validateExportLine(source, output fs.CleanPath, algo algorithm.Algorithm, force bool) (checksum.Path, error) {
	relPath := checksum.FromTrusted(filepath.Base(source.String()))

	// The hash of any file is computable; only writing it into a checksum line that a parser
	// cannot recover (SFV ';' comment / eaten trailing space) is refused, here at export time.
	if perr := hashfn.ValidatePathForFormat(relPath, algo); perr != nil {
		return checksum.Path{}, fmt.Errorf("cannot export %s as checksum line: %w", relPath.String(), perr)
	}

	// The output must not be the file being hashed (or a hard-link/symlink alias): writing the
	// checksum line over the source would destroy its content, and --force would silently allow it.
	if same, err := fs.SameFile(source, output); err != nil {
		return checksum.Path{}, fmt.Errorf("cannot compare source and output: %w", err)
	} else if same {
		return checksum.Path{}, fmt.Errorf("refusing to overwrite source file: %s", output.String())
	}

	if err := fs.ShouldOverwrite(output, force); err != nil {
		return checksum.Path{}, err
	}

	return relPath, nil
}

func writeChecksumLine(result servicehash.HashResult, sourcePath, outputPath fs.CleanPath, force bool) error {
	algo, err := algorithm.AlgorithmFromExtension(outputPath.String())
	if err != nil {
		return fmt.Errorf("cannot determine algorithm from extension of %s: %w", outputPath.String(), err)
	}

	hashStr, ok := result.Hashes[algo]
	if !ok {
		return fmt.Errorf("algorithm %s not calculated; add it to --algorithms", algo.String())
	}

	// Re-check the destination: the pre-hash pass may have run long before this write, so a file
	// created or replaced in between must still be refused.
	relPath, err := validateExportLine(sourcePath, outputPath, algo, force)
	if err != nil {
		return err
	}

	line := walk.FormatLine(relPath, hashStr, algo)
	if err := os.WriteFile(outputPath.String(), []byte(appmeta.FormatExportedFile(line)), 0o644); err != nil {
		return fmt.Errorf("failed to write file: %w", err)
	}

	log.Info().
		Str("checksum_file", outputPath.String()).
		Str("algorithm", algo.String()).
		Str("hash", hashStr).
		Msg("Hash exported to checksum file")

	return nil
}

// NewCmd assembles the hash subcommand and its flags for the root command.
func NewCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "hash <file>",
		Short: "Calculate hash of a single file",
		Long: strings.Trim(dedent.Dedent(`
			Calculate hash of a single file using algorithms specified in configuration.
			Algorithms can be configured via hash.algorithms setting.
			Use --algorithms to override the configuration for a single invocation
			(repeatable, or comma-separated, e.g. --algorithms .md5 --algorithms .sha256 or --algorithms .md5,.sha256).

			Use --export to write a checksum line to file. Repeat the flag to export
			multiple algorithms at once; the algorithm is inferred from the file extension.
			Exported algorithms must be listed in --algorithms (or hash.algorithms setting).
			By default, export refuses to overwrite an existing file (exit code 1).
			Pass --force to overwrite it without prompting.

			Supported algorithms: .sfv (CRC32), .md4, .md5, .sha1, .sha256, .sha384, .sha512, .sha3-256, .sha3-384, .sha3-512, .blake3, .xxh3, .xxh128.

			The file to hash must exist and be a regular file; a refused or failed export is a failure.`,
		), "\n") + "\n\n" + base.ExitCodesHint,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return base.RunCommand(cmd, args, execHash)
		},
	}

	cmd.Flags().StringSlice("algorithms", nil, "comma-separated or repeatable list of algorithm extensions with leading dots (overrides hash.algorithms)")
	cmd.Flags().StringArray("export", nil, "write checksum line to file (repeatable; algorithm determined by extension; requires matching --algorithms entry)")
	cmd.Flags().Bool("force", false, "overwrite existing output file without prompting")

	return cmd
}
