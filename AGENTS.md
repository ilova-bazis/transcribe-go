# AGENTS.md

## Purpose

- This repository is a small Go CLI for offline audio transcription.
- The main entrypoint is `cmd/transcribe/main.go`.
- Most implementation code lives under `internal/`.
- Agents should preserve the current simple, idiomatic Go structure.

## Spec Precedence

- `specs.md` is the source of truth for product behavior and external contracts.
- If current code differs from `specs.md`, follow `specs.md` for CLI behavior, outputs, schemas, exit codes, validation, and runtime expectations.
- Use the current codebase for implementation patterns and package boundaries, not as proof that the current product behavior is correct.
- Preserve existing behavior when possible, but prioritize spec compliance when the two conflict.

## Repository Layout

- `cmd/transcribe/`: CLI entrypoint and flag parsing.
- `internal/config/`: shared structs for config, chunks, segments, and metadata.
- `internal/splitter/`: media duration lookup, silence detection, and chunk extraction.
- `internal/worker/`: chunk-level transcription orchestration and whisper output parsing.
- `internal/whisper/`: whisper.cpp command construction, model resolution, and downloads.
- `internal/merge/`: chunk merge and overlap deduplication.
- `internal/output/`: output writers; current implementation includes TXT, JSON, and SRT helpers, but the required external contract is defined by `specs.md`.
- `internal/utils/`: logging, subprocess helpers, duration parsing, JSON reads, cache paths.
- `specs.md`: product/spec requirements for the transcription CLI.

## Existing Agent Rules

- No existing `AGENTS.md` was present before this file was created.
- No Cursor rules were found in `.cursor/rules/`.
- No `.cursorrules` file was found.
- No Copilot instructions were found in `.github/copilot-instructions.md`.
- If any of those files are added later, merge their requirements into this document.

## Tooling Summary

- Language: Go.
- Module file: `go.mod`.
- Go version declared: `1.25`.
- There is no `Makefile`.
- There is no CI config in the repository.
- There is no lint config such as `.golangci.yml`.
- There are currently no `*_test.go` files.

## Required Product Contract

- Build and maintain a local offline CLI wrapper around `whisper.cpp` for archive pipelines.
- Keep the tool focused on one-input transcription work; do not add HTTP services, interactive UI, cloud inference, database integration, or archive object management unless the spec changes.
- Favor deterministic pipeline behavior: stable filenames, stable schemas, stable defaults, and machine-usable exit behavior.
- Accuracy is the default priority for v1; do not optimize for speed in ways that weaken the intended transcription quality without an explicit user request.
- Support multilingual transcription with first-class `en`, `tg`, and `ru` behavior.
- Preserve the original spoken language transcription; do not add translation behavior unless explicitly requested.

## CLI Contract Expectations

- The CLI should expose one main transcription command.
- Treat the spec's external flag contract as the target shape even if the current code uses different flag names.
- Required spec inputs are the input audio path, output directory, and model reference.
- Support configurable Whisper binary and model paths.
- Support explicit language mode for `en`, `tg`, and `ru`, plus auto-detect behavior when language is not supplied.
- Prefer explicit language hints over auto-detect when both are in play.
- Keep argument validation early and explicit, especially for mutually exclusive or invalid combinations.

## Output Contract Expectations

- The required output contract is defined by `specs.md`, not by the current filenames in the codebase.
- Required spec outputs are `transcript_v1.txt`, `transcript_v1.json`, and `run_v1.json`.
- Do not treat current `.srt` output or base-name-derived output filenames as the final public contract unless the user explicitly asks for compatibility behavior.
- Keep output filenames deterministic.
- If required outputs already exist and overwrite behavior is not enabled, fail before final output writes.
- Preserve trailing newlines in generated text and JSON outputs where the contract requires them.

## Failure And Validation Expectations

- Stable non-zero exit codes matter; do not collapse all failures into one generic behavior if you are implementing spec-facing error handling.
- On success, validate required outputs, JSON validity, trailing newlines, and segment timestamp consistency.
- On failure, write `run_v1.json` when possible if the output directory is writable.
- Avoid leaving partial final outputs with success filenames after failed runs unless they are clearly marked invalid.
- Prefer atomic replacement of final required outputs when overwrite behavior is enabled.
- No-speech cases should be treated as successful, spec-defined outcomes rather than generic failures.

## Language And Model Expectations

- Preserve explicit support for `en`, `tg`, and `ru`.
- Support auto-detect fallback when no language is provided.
- If explicit language is supplied, prefer it over auto-detect heuristics.
- Be careful with Tajik/Russian ambiguity; warning metadata is preferable to silently masking uncertainty.
- The v1 default model expectation is multilingual `large-v3`.
- Do not assume English-only `.en` models are valid for non-English requests.
- If you add model validation logic, fail fast for incompatible English-only models when non-English transcription is requested.

## Privacy And Offline Behavior

- The intended runtime behavior is offline and local-first.
- Do not add telemetry, cloud fallback, uploads, or remote logging.
- Avoid hidden network calls during normal runtime behavior.
- The current code may download missing models; if you touch that behavior, keep `specs.md` in mind and avoid making runtime network access more central to normal operation.
- Keep the filesystem contract local and predictable.

## Build Commands

- Build the CLI package: `go build ./cmd/transcribe`
- Build a named binary: `go build -o transcribe ./cmd/transcribe`
- Build all packages: `go build ./...`
- Run without building: `go run ./cmd/transcribe --input <file> --out <dir>`

## Format Commands

- Format all packages: `go fmt ./...`
- Apply canonical formatting directly: `gofmt -w .`
- Prefer `gofmt` output over manual formatting choices.

## Lint / Static Analysis

- Run vet: `go vet ./...`
- There is no repo-specific linter configuration.
- If you introduce a linter in the future, document it here and keep it consistent with existing style.

## Test Commands

- Run all tests: `go test ./...`
- Run tests in one package: `go test ./internal/worker`
- Run verbose tests in one package: `go test -v ./internal/worker`
- Run a single test by name: `go test ./internal/worker -run '^TestName$'`
- Run a single test across packages: `go test ./... -run '^TestName$'`
- Run a single subtest: `go test ./internal/worker -run 'TestName/subcase'`
- Because there are currently no tests, the commands above are conventions for future test work.

## External Runtime Dependencies

- `ffmpeg` and `ffprobe` must be available in `PATH`.
- A `whisper.cpp` binary must be available in `PATH` or via `WHISPER_CPP_BIN`.
- GPU detection currently checks `nvidia-smi`.
- The current implementation may download missing models from Hugging Face, but agents should not treat network-backed model acquisition as the desired steady-state runtime contract.
- Be careful not to break the spec's offline runtime assumptions unless the user explicitly requests it.

## General Editing Rules

- Keep changes small and local when possible.
- Preserve current package boundaries unless there is a clear design reason to move code.
- Follow existing naming and struct patterns before introducing new abstractions.
- Prefer standard library solutions first.
- Do not add dependencies casually; there are none beyond the standard library right now.
- Avoid speculative refactors unrelated to the requested task.

## Imports

- Use standard Go import grouping.
- Group standard library imports first.
- Separate local module imports with one blank line.
- Let `gofmt` manage import formatting.
- Avoid alias imports unless required to resolve a collision.
- Avoid dot imports.

## Formatting

- Always leave files `gofmt`-clean.
- Use tabs and standard Go indentation.
- Keep lines readable; do not manually align code in ways `gofmt` will undo.
- Use multiline composite literals when they improve clarity.
- Keep function signatures readable rather than compressed.

## Types and Data Modeling

- Prefer concrete structs for internal domain data.
- Use exported structs only when they must cross package boundaries.
- Keep field names descriptive and aligned with current config/result models.
- Prefer typed fields over `any` in internal logic.
- Reserve `map[string]any` for dynamic external JSON boundaries, such as whisper output parsing.
- If repeated JSON shapes stabilize, consider introducing typed structs instead of spreading assertions.

## Naming Conventions

- Exported identifiers use `PascalCase`.
- Unexported helpers use `camelCase`.
- Package names stay short and lowercase.
- Preserve existing acronym style: `JSON`, `TXT`, `SRT`, `VAD`, `GPU`.
- Keep CLI flag names kebab-case, matching the current command-line interface.
- Prefer clear names over abbreviations unless the abbreviation is already established in the repo.

## Error Handling

- Use explicit `if err != nil` checks and return early.
- Add context to errors with `fmt.Errorf` when the caller needs more detail.
- Preserve command, stdout, and stderr details for subprocess failures.
- Reuse `utils.CommandError` for external command failures when practical.
- Do not silently swallow errors unless the fallback behavior is intentional and obvious.
- Avoid `panic` for normal control flow.
- In `main`, keep user-facing failures direct and exit non-zero.

## Logging and Output

- Use `utils.LogStage(stage, message)` for operational logs.
- Keep log messages concise and stage-oriented.
- Do not log full transcript text by default unless the task explicitly requires it.
- Keep CLI stdout/stderr behavior simple and predictable.
- Preserve trailing newlines in generated text outputs where the existing code does so.

## JSON and Serialization

- Match current snake_case JSON key style.
- Keep output payloads deterministic when possible.
- Prefer stable field names over clever nesting changes.
- Append a trailing newline to JSON files if you touch output writers.
- Be careful when changing output schemas; downstream pipeline consumers may depend on them.
- When implementing spec-facing outputs, include the required transcript, language, timing, engine, segment, warning, and no-speech information described in `specs.md`.
- Prefer explicit schema/version fields for public output payloads.

## CLI and Config Changes

- Add flags in `cmd/transcribe/main.go` unless there is a strong reason to move parsing logic.
- Validate mutually exclusive or invalid flag combinations early.
- Keep defaults explicit and easy to trace.
- If you add environment variables, document them in this file and in user-facing docs.
- Preserve backward compatibility for existing flags unless the user explicitly asks for a breaking change, but do not let backward compatibility block compliance with `specs.md` when the public contract must change.

## Concurrency and Worker Behavior

- Keep chunk processing deterministic where ordering matters.
- Respect the current sequential path when prompt carry is enabled.
- Prefer simple synchronization with clear ownership of channels and wait groups.
- If you change concurrency behavior, review error propagation and result ordering carefully.

## Filesystem and Path Handling

- Prefer `filepath.Join` and other standard path helpers for new code.
- Avoid duplicating custom path-join helpers unless you are cleaning them up consistently.
- Create directories via existing helpers such as `utils.EnsureDir` when appropriate.
- Be careful with temp and output file naming because downstream tools may rely on stable layouts.

## Tests to Add When Touching Behavior

- Add package-level unit tests for pure logic when possible.
- Favor tests around duration parsing, timestamp formatting, overlap dedupe, and segment parsing.
- For subprocess-heavy code, isolate argument construction and parsing so they can be tested without external binaries.
- If you add tests for command generation, assert exact flags and ordering where behavior matters.
- Add coverage for explicit `en`, `ru`, and `tg` flows, auto-detect behavior, no-speech handling, corrupted input, missing model behavior, and deterministic output/schema validation.
- Add coverage for English-only model rejection if you implement that validation path.

## When Making Larger Changes

- Update this file if build, lint, test, or style expectations change.
- Mention new external dependencies clearly.
- Keep `specs.md` aligned with implementation if behavior changes materially.
- Call out breaking output or CLI changes in your final response.
- If the code still intentionally differs from `specs.md` after your change, call out the remaining gap clearly in your final response.

## Practical Agent Guidance

- Read the package you are changing and its direct neighbors before editing.
- Mirror existing patterns instead of importing styles from unrelated Go projects.
- Prefer the smallest safe fix first.
- Run relevant `go fmt`, `go vet`, and `go test` commands after changes when possible.
- If tests do not exist for a changed logic path, consider adding focused ones.
