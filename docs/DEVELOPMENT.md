# HashVerifier Development Guide

This document contains information for developers and builders of the project.

## Requirements

**For native build:**

- Go 1.25 or later
- GTK3 development libraries (for GUI)

> **Note:** For native (non-Docker) builds, GTK3 development libraries are required. Platform-specific installation instructions are available in the [gotk3 wiki](https://github.com/gotk3/gotk3/wiki).

**For Windows builds:**

- For native Windows builds, a special Go compiler with Windows 7 support is used: [go-legacy-win7](https://github.com/thongtech/go-legacy-win7)

**For macOS DMG builds:**

- A macOS host matching the target architecture (`make macos-arm64` on Apple Silicon, `make macos-amd64` on Intel), with Xcode Command Line Tools (or a full Xcode installation).
- Perl 5 with the `XML::Parser` module (`brew install perl-xml-parser`), required by GTK-OSX's `intltool`.
- The first run builds the GTK-OSX dependency silo via jhbuild (expect 1–2 hours; later runs reuse `~/gtk/inst`). `FORCE_GTK_OSX_REBUILD=1 make macos-arm64` bypasses the reuse check.
- With a preinstalled Rust (rustup), `cargo-c` is installed into it automatically (required by librsvg); otherwise the toolchain bootstraps its own Rust.

**For Docker build:**

- Docker
- Docker Compose v2 (invoked as `docker compose`, not the legacy `docker-compose` binary)

## Build from Source

```bash
# Clone repository
git clone https://github.com/ostapkonst/HashVerifier.git
cd HashVerifier

# Choose target and execute it with `make <target>`
make help
```

> Run and build the package with `make run` / `make build` (or `go run .` from `src/`).
> `go run main.go` / `go build main.go` compile only that one file and fail on the
> per-OS helpers (`bundle_*.go`, `launchargs_*.go`).

## Smoke Tests

`make smoke` builds the native binary and runs the CLI smoke suite (`tests/smoke/`) against
it. The suite covers every CLI command — config, generate, verify, hash, discover, and the
argument dispatcher — with per-command group files, shared prerequisites, fixtures and
assertions in `lib/`, and per-group pass/fail/timing statistics. It runs in a temporary sandbox
with isolated `HOME` and `XDG_CONFIG_HOME` (deleted on exit; `SMOKE_KEEP=1` preserves the
sandbox for debugging). GUI mode is not covered.

The suite is Linux-only. `tests/smoke/lib/prereqs.sh` runs before the first group and exits
with code `2` when the host is not Linux or a required command is missing, listing every
missing command at once. The requirements are bash, GNU coreutils (`sha256sum`, `sha1sum`,
`md5sum`, `cut`, `head`, `readlink`, `mktemp`, `mkdir`, `cp`, `mv`, `rm`), `grep`, and python3 with its
`zlib` module (the independent CRC-32 oracle). macOS and Windows/MSYS are rejected on purpose:
the oracles rely on GNU coreutils output, and the Windows build is GUI-only with `%APPDATA%`
outside the sandbox.

The suite is a CI gate: the PR workflow runs it for Go/test/build changes, and the release
workflow requires it before building any artifact.

## Versioning

The project uses calendar versioning: `YYYY.M.D` (for example `2026.9.26`). Versions
are not zero-padded, so a version always starts with a digit and has exactly three
numeric segments.

The canonical version has **no `v` prefix**. The prefix is used only where the tag form
is displayed — the Git tag, the GitHub Release title, and the version compiled into the
binary:

| Where | Form | Example |
| --- | --- | --- |
| Git tag | `v` + version | `v2026.9.26` |
| GitHub Release title | `v` + version | `Release v2026.9.26` |
| In-app version (`appmeta.Version`) | `v` + version | `v2026.9.26` |
| Package metadata and artifact names | version | `2026.9.26` |

`make` derives the bare version from the latest tag (`git describe --tags --abbrev=0`,
then strips a leading `v`) and passes it unchanged to every build target. The release
workflow input is the bare version (`2026.9.26`); the tag and the Release title are
created as `v<version>`. When injecting `appmeta.Version`, the build prepends `v`, so
the About dialog, checksum-file headers, and crash reports show the tag form while
package metadata and artifact names stay bare. If the repository has no tags, the
version falls back to `0.0.0` (`v0.0.0` in the app).

Each package format imposes its own rules, which is why the prefix cannot be part of
the version: Debian requires the version to start with a digit, RPM forbids `-`, Apple
accepts only digits and periods in `CFBundleShortVersionString`, and the Windows
version fields are numeric. Local builds report the version of the latest tag; they do
not carry commit or dirty-state suffixes.

## Project Structure

```
HashVerifier/
├── .github/workflows/    # GitHub Actions CI/CD
├── build/                # Build and packaging files, grouped by platform
│   ├── docker/           # Shared Docker image for Linux/Windows binaries
│   ├── linux/            # DEB/RPM/AppImage scripts, Dockerfiles, .desktop, MIME, SVG icons
│   ├── macos/            # GTK-OSX silo prep, .app bundle, DMG build/verify/diagnose, PNG icons
│   ├── windows/          # Inno Setup script, VERSIONINFO, ICO icons
│   ├── extra-dependencies.txt
│   ├── generate-notices.go
│   └── validate.sh
├── docs/                 # Documentation
├── flatpak/              # Required to publish an application on Flathub
├── tests/smoke/          # CLI smoke suite (make smoke): per-command groups, shared prereqs/fixtures/assertions
├── src/                  # Go source code
│   ├── main.go           # Application entry point (CGO + dispatch)
│   ├── bundle_*.go       # macOS .app bundle environment setup (build-tag split: darwin / other)
│   ├── launchargs_*.go   # macOS LaunchServices argument normalization (build-tag split: darwin / other)
│   ├── go.mod            # Go module manifest
│   ├── go.sum            # Go module checksums
│   └── internal/         # All application Go code
│       ├── appmeta/      # Identity (Name/Version/Link) + checksum-file header/footer formatters
│       ├── domain/       # Algorithm metadata, format rules, scan policy, and path/stream helpers (algorithm, checksum, embedded, exclude, hashfn, hidden, parser, result, scan, walk)
│       ├── service/      # Use-case orchestration (generate, verify, hash, discover)
│       ├── adapter/      # User-facing interfaces (Cobra CLI, GTK3 GUI)
│       │   ├── cli/      # One package per subcommand (generate, verify, hash, discover, config) plus base/ for shared helpers
│       │   └── gui/      # GTK3 interface: app/ lifecycle, base/ shared tab infrastructure, widgets/ shared UI, and one package per tab (generate, verify, hash, discover)
│       ├── driver/       # YAML settings persistence + validation + display (yamlconfig package)
│       └── platform/     # Cross-platform infrastructure (crash, editor, env, eol, errs, flatpak, fs, opendocs, reveal, shutdown)
├── .dockerignore         # Docker build context exclusions
├── .gitattributes        # Git attributes (line endings, binary files)
├── .gitignore            # Git ignore rules
├── .golangci.yml         # Go linter configuration
├── LICENSE               # MIT License
├── Makefile              # Build automation
├── README.md             # Main documentation
└── THIRD_PARTY_NOTICES   # Third-party software notices
```

### Maintaining This Section

The tree above is the canonical map of `src/internal/` and **must stay in sync with the codebase**. Update it in the same commit whenever you:

- **add** a new package → add a line and a one-word role comment if the role is not obvious;
- **rename** a package → update both the directory and the comment;
- **move** files between packages → delete from the old location, add at the new one;
- **remove** a package → delete its line.

## Architecture Layers

The codebase follows a layered architecture:

- **`domain/`** — Algorithms, checksum-file paths, format rules, and local file/stream helpers. No framework, adapter, or settings dependencies; the only platform dependency is `platform/fs`, which itself depends on no other layer.
- **`service/`** — Use-case orchestration. Wires domain types into workflows (generate / verify / hash / discover).
- **`driver/`** — Concrete I/O implementations (YAML persistence lives here).
- **`platform/`** — OS and runtime infrastructure (crash, editor, env, eol, errs, flatpak, fs, opendocs, reveal, shutdown).
- **`adapter/`** — User-facing interfaces. Each adapter is independently swappable:
  - `adapter/cli` is a Cobra command tree. One package per subcommand (`generate`, `verify`, `hash`, `discover`, `config`).
  - `adapter/gui` is a GTK3 graphical interface. One package per tab (`generate`, `verify`, `hash`, `discover`).
  - A future `adapter/http` or `adapter/tui` could be added without touching the layers below.
  - Both adapters share the same logical structure: **entry + `base/` for cross-cutting helpers + one package per use-case**.
- **`appmeta/`** — Application identity (`Name`, `Version`, `Link`) and checksum-file header/footer formatters; `Version` is overridden via `-ldflags` at build time.

## Path Boundaries

Raw path strings are allowed only at input boundaries: CLI, GTK entries/model, URI-list. Convert immediately and keep typed paths across layers:

- **`fs.CleanPath`** — a host path, cleaned but not necessarily absolute;
- **`checksum.Path`** — a path inside a checksum file, never a host path.

Use `fs.NewCleanPath`, `fs.NewOptionalCleanPath`, or `fs.CleanPathFromTrusted` at the boundary; stringify only for APIs that require it. Basenames, filter patterns, and GTK tree-path indices remain strings.

## Technologies

- **Language:** Go 1.25
- **CLI Framework:** [Cobra](https://github.com/spf13/cobra)
- **GUI Toolkit:** [gotk3](https://github.com/gotk3/gotk3) (GTK3 bindings)
- **Logging:** [zerolog](https://github.com/rs/zerolog)
- **Cryptography:** [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto) (MD4), [blake3](https://github.com/lukechampine/blake3), [xxh3](https://github.com/zeebo/xxh3) (XXH3, XXH128)
- **Directory walk:** [godirwalk](https://github.com/karrick/godirwalk)
- **Settings format:** [yaml.v3](https://gopkg.in/yaml.v3)

## Crash Reporting

Every goroutine that runs user-triggered work must use `crash.Go(name, fn)` instead of bare `go fn`; the main goroutine defers `crash.Recover()`. This routes any recovered panic to the configured Sinks:

- Linux: `journalctl -t HashVerifier` (priority `err`).
- macOS: Unified Logging via `os_log` (subsystem `io.github.ostapkonst.HashVerifier`, category `crash`, level `error`); view with `sudo log show --predicate 'subsystem == "io.github.ostapkonst.HashVerifier"'` or Console.app.
- BSD: traditional syslog under `LOG_USER` (priority `err`).
- Windows: Event Viewer → Windows Logs → Application; entries show under Source `Application` with Event ID `1000`.

Syslog and Unified Logging carry a ~1 KB payload per entry, so a long report is split into several entries: only the first one holds the header and the metadata, the rest continue the stack. Windows truncates instead of splitting, and keeps the header.

A few long-lived infrastructure goroutines are started directly instead: the `driver/yamlconfig` save worker (which recovers and logs its own panics), the GUI shutdown waiter in `adapter/gui/app` (which defers its own `crash.Recover`), and the internals of `platform/shutdown` and `platform/crash`.

A recovered panic triggers `os.Exit(2)` after sinks complete, so stderr carries the metadata plus a footer pointing to the OS log and the issue tracker; the OS log sinks carry the same report including the goroutine stack (captured up to 64 KiB). The reporter is always active, even under `HASHVERIFIER_NO_CONFIG=1` — otherwise ephemeral CI runs lose crash detail.

Panics raised on the GTK thread itself (signal handlers, `widgets.IdleAdd` callbacks) unwind through the C frames of `gtk_main()` back into the main goroutine and are caught by its `crash.Recover` defer, so sinks are written before `os.Exit(2)` cuts the process short.

## Contributing

Contributions are welcome! Please feel free to submit issues and pull requests.

## Commenting Style

Comments explain the **why** behind non-obvious decisions, not restate what the code already says; anything that adds noise — section markers, English translations of code — is best left out. Multi-paragraph godoc is acceptable when the contract is non-trivial (lifecycle invariants, single-run semantics, error-mapping tables).

Examples use generic names (`archive.sha256`, `data.sha256`, `bundle.tar.md5`). Never name a real-world file, package, product, or project in a comment or in the documentation — a generic name carries the same meaning and keeps the text free of third-party identifiers.

**Every internal package** carries one `// Package <name>` line, and **every exported identifier** has a godoc (enforced by review — the project lints with `golangci-lint`, which does not include `golint`/`revive`; standard interface methods like `error.Error` and `fmt.Stringer.String` are exempt). Godoc answers **why** or non-obvious behavior rather than `// X returns Y.` form. Trivial one-line wrappers (factory constructors, getters) are exempted — the function name is the contract.

Keep package godoc to a short paragraph (**1–3 lines**); function, type and method godoc to **1–4 lines** of roughly **140 chars** each (extend the cap when the contract demands it — e.g. lifecycle invariants, error-mapping tables, ownership of state channels); block comments above functions to **six lines**; inline comments to **one line**. Blank `//` lines between godoc paragraphs are allowed and follow the standard Go convention — `go doc` renders them as separate paragraphs.

Existing **"why"** comments (such as the C-macro ordering in `drag_dest_unset.go`, the `component-aware` matching in `exclude.Matcher`, or the `defaultTimeout` trade-off in `shutdown`) are preserved **verbatim** across refactors; the caps above apply to *new* comments.

All comments are in English; see [Notes](#notes) for the spelling convention. Tool directives such as `//nolint:*`, `//go:embed`, `// #cgo`, `// #include`, and C macros are kept **verbatim** since the tooling depends on them.

### Error Combining Order

When combining two errors via `errors.Join(a, b)` or `fmt.Errorf("%w: %w", a, b)`, place the **first-occurred (root) cause FIRST**. The `platform/errs` package walks the error chain via `Unwrap() []error` and returns the **first** non-nil peer to `UnwrapAndNormalize`, which then formats that text for the user. Concretely:

- `errors.Join(rootCauseErr, laterConsequence)` — user sees `rootCauseErr`
- `fmt.Errorf("%w: %w", underlyingCause, sentinel)` — user sees `underlyingCause`

The "first-occurred" error is what the user typically needs to debug: it's the trigger, and later errors in the chain are its consequences. For peer collections (multiple independent failures joined in a slice), `errors.Join(errs...)` is fine — order is registration/execution order.

## Notes

All user-facing strings, identifiers, and documentation in this project use **American English** spelling (e.g., `canceled`, not `cancelled`; `color`, not `colour`). This convention matches the Go standard library (e.g., `context.Canceled`) and keeps the codebase internally consistent. Please follow the same spelling when contributing new code, messages, or docs.
