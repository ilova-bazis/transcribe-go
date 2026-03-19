# Implementation Plan

## Goal

Rewrite the codebase so it aligns directly with `specs.md`.

## Rewrite Principles

- `specs.md` is the source of truth.
- Backward compatibility with the current CLI, output files, and runtime behavior is not required.
- Prefer controlled, phase-by-phase delivery over a single large rewrite.
- Keep each phase independently reviewable and testable.

## Phase 0: Contract Freeze

### Scope

- Convert `specs.md` into an implementation checklist.
- Freeze the required public contract for:
  - CLI flags
  - output file names
  - output schemas
  - exit codes
  - no-speech handling
  - overwrite semantics
  - failure metadata

### Deliverables

- A code-facing checklist of must-have spec requirements.
- Clear decisions on what is in scope for the first compliant version.

### Verification

- Every later phase maps to a named requirement in `specs.md`.

## Phase 1: CLI Surface Rewrite

### Scope

- Replace the current public CLI shape with the spec-facing interface.
- Make the required inputs match `specs.md`:
  - `--input`
  - `--output-dir`
  - `--model`
- Add the key optional spec-facing flags needed for v1 behavior.
- Remove dependency on current flag naming as a public contract.

### Work Chunks

- Rewrite flag parsing in `cmd/transcribe/main.go`.
- Update config structures under `internal/config/` to reflect the new CLI contract.
- Add early validation for invalid or mutually exclusive combinations.
- Validate explicit language values against `en`, `tg`, and `ru`.

### Verification

- The CLI accepts the spec-facing flags and rejects invalid inputs before running transcription.

## Phase 2: Exit Codes And Error Taxonomy

### Scope

- Replace generic failure exits with stable spec-defined exit codes.
- Introduce internal error classification so failures can be mapped consistently.

### Work Chunks

- Define a small error taxonomy package or internal error model.
- Map argument, input, output-dir, ffmpeg, whisper, model, transcription, validation, and timeout failures.
- Update `main` to exit with spec-defined status codes.

### Verification

- Simulated failures produce the correct non-zero exit code category.

## Phase 3: Output Contract Skeleton

### Scope

- Replace basename-derived public outputs with deterministic v1 filenames.
- Introduce overwrite preflight checks.
- Separate required public outputs from optional extra artifacts.

### Work Chunks

- Add output path planning for:
  - `transcript_v1.txt`
  - `transcript_v1.json`
  - `run_v1.json`
- Fail early if required files already exist and overwrite is disabled.
- Reclassify extra outputs such as SRT or raw artifacts as optional/non-contract files.

### Verification

- A run writes deterministic spec-named outputs only.

## Phase 4: Run Metadata Foundation

### Scope

- Add a run-level metadata object that exists from startup to shutdown.
- Ensure `run_v1.json` can be written on both success and failure.

### Work Chunks

- Define a run metadata model.
- Capture invocation settings, resolved paths, timing, outputs, warnings, and errors.
- Write `run_v1.json` whenever the output directory is writable.

### Verification

- Successful and failed runs both generate machine-readable run metadata when possible.

## Phase 5: Transcript JSON Schema Rewrite

### Scope

- Replace the current minimal transcript JSON with the spec-facing schema.

### Work Chunks

- Define a typed or carefully structured payload for `transcript_v1.json`.
- Include:
  - schema/version fields
  - status/task fields
  - top-level transcript text
  - no-speech indicator
  - language metadata
  - engine metadata
  - audio metadata
  - indexed segment list in milliseconds
  - warnings
  - timing metadata
- Update merge/output code to populate the new schema.

### Verification

- The output JSON shape matches the v1 schema described in `specs.md`.

## Phase 6: Validation Layer

### Scope

- Add explicit success validation before the run is marked complete.

### Work Chunks

- Validate file existence for required outputs.
- Validate JSON parseability.
- Validate trailing newlines.
- Validate monotonic and non-negative segment timestamps.
- Validate language metadata consistency.
- Validate no-speech marker behavior.

### Verification

- Broken outputs fail validation and return the output-validation exit category.

## Phase 7: Atomic Final Writes

### Scope

- Prevent partial success-named outputs on failure.
- Implement overwrite-safe final writes.

### Work Chunks

- Write required outputs to temporary staging files.
- Validate staged outputs before promoting them.
- Atomically rename staged files into final public filenames.
- Clean up staged files on failure.

### Verification

- Failed runs do not leave misleading final output files behind.

## Phase 8: Language And Model Rules

### Scope

- Implement the spec-defined language workflow and model checks.

### Work Chunks

- Formalize explicit vs auto language mode.
- Track requested, detected, and used language separately.
- Prefer explicit language when supplied.
- Add English-only model rejection for non-English requests.
- Remove or neutralize current Tajik-specific model behavior unless it is required by `specs.md`.

### Verification

- Explicit `en`, `ru`, and `tg` requests behave correctly.
- Auto mode records detected language when available.
- Invalid model/language combinations fail fast.

## Phase 9: Normalization Pipeline And Temp Lifecycle

### Scope

- Make normalization an explicit internal pipeline stage.
- Clean temporary files by default.

### Work Chunks

- Normalize input audio once with deterministic `ffmpeg` settings.
- Use normalized audio as the input for downstream transcription stages.
- Introduce temp-path management.
- Add optional temp retention for debugging.

### Verification

- Normalization matches `specs.md` and temp artifacts are cleaned unless retention is enabled.

## Phase 10: Logging Contract

### Scope

- Replace ad hoc logging with spec-aligned logging modes.

### Work Chunks

- Add text and JSON log formats.
- Add concise default mode and verbose mode.
- Ensure logs cover normalization, transcription, output writes, validation, and warnings.
- Keep transcript text out of logs by default.

### Verification

- Logging behavior is predictable and does not carry machine-critical result data that should live in output files.

## Phase 11: Timeout Control

### Scope

- Add timeout handling as a first-class execution concern.

### Work Chunks

- Introduce `--timeout-seconds` handling.
- Apply timeout control to the full run or wrapped subprocess stages.
- Map timeout failures to the dedicated exit code.
- Ensure timed-out runs still attempt failure metadata output.

### Verification

- Forced timeout scenarios fail cleanly and produce the right exit behavior.

## Phase 12: Test Coverage And Hardening

### Scope

- Build a minimal but meaningful safety net around the new contract.

### Work Chunks

- Add unit tests for:
  - duration parsing
  - timestamp formatting/parsing
  - merge dedupe behavior
  - language/model validation
  - output validation
  - exit code mapping
- Add contract-focused integration tests for:
  - required output filenames
  - no-speech behavior
  - failure metadata
  - language modes
  - schema validity

### Verification

- `go test ./...` covers the critical spec-facing behavior.

## Recommended Milestones

### Milestone A

- Phase 0
- Phase 1
- Phase 2
- Phase 3

Result: the public CLI and output surface is aligned in shape.

### Milestone B

- Phase 4
- Phase 5
- Phase 6
- Phase 7

Result: output files, metadata, validation, and failure handling follow the spec.

### Milestone C

- Phase 8
- Phase 9
- Phase 10
- Phase 11

Result: runtime behavior, language handling, normalization, logging, and timeout control align with the spec.

### Milestone D

- Phase 12

Result: the rewritten implementation has a useful regression safety net.

## High-Risk Areas

- The CLI and output contract rewrite will touch nearly every layer.
- `run_v1.json`, atomic writes, and validation are cross-cutting concerns.
- Language/model handling needs care because current Tajik-specific logic should not silently survive the rewrite.
- Normalization and temp lifecycle changes may require significant restructuring in `internal/splitter/` and surrounding orchestration.

## Suggested Execution Order

- Start with the public contract first.
- Then stabilize output generation and validation.
- Then rework runtime behavior and operational concerns.
- Keep test work active as soon as stable seams appear.
