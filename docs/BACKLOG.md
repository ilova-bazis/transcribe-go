# Backlog

## Purpose

This file tracks known conflicts between the current implementation and the target behavior in `specs.md`, plus intentional follow-up work that is not part of the immediate spec-alignment rewrite.

## Current Direction

- The repository should be rewritten to match `specs.md` directly.
- Backward compatibility with the current CLI/output behavior is not required.
- Current implementation details are not a contract unless they are also required by `specs.md`.

## Known Conflicts With `specs.md`

### CLI Contract

- Current flags do not match the spec-facing interface.
- The current CLI uses flags like `--out` and `--lang`, while `specs.md` defines `--output-dir`, `--language`, `--language-mode`, and other spec-facing flags.
- The current CLI also makes `--model` optional with a default, while the spec treats it as a required external input.

### Exit Codes And Validation

- The current implementation exits with generic failure behavior instead of the stable exit code contract in `specs.md`.
- Required validation rules are not fully implemented yet, including post-run validation of required files, timestamps, language consistency, and trailing newlines.

### Output Files And Schema

- The current code writes output files based on the input basename.
- The spec requires deterministic output names:
  - `transcript_v1.txt`
  - `transcript_v1.json`
  - `run_v1.json`
- The current JSON output is much smaller than the required schema and does not include the full language, engine, timing, warning, and run metadata contract.
- The current SRT output exists, but it is not part of the required public v1 contract in `specs.md`.

### Failure Behavior

- `run_v1.json` is not currently written on success or failure.
- The current code does not implement the required overwrite checks, atomic final writes, or failure-safe output handling defined in `specs.md`.

### Offline Runtime Expectations

- The current implementation may download models at runtime.
- The target product behavior in `specs.md` is offline and local-first, so this behavior should not become more central to the runtime contract.

## Tajik Model Follow-Up

### Current Situation

- `specs.md` currently defines the v1 target around standard multilingual Whisper model behavior, with multilingual `large-v3` as the default expectation.
- The current repository also contains Tajik-specific model behavior that is not a reliable long-term contract.

### Important Note For Future Work

- Standard multilingual Whisper models are currently not considered good enough for Tajik in the long term.
- We expect Tajik model behavior to change in the future after further evaluation and model selection work.
- That future work is intentional, but it is not the current implementation target.

### Decision For The Current Rewrite

- For now, the codebase should follow `specs.md` exactly.
- Do not preserve or expand the current Tajik-specific model behavior unless it is required to satisfy `specs.md`.
- Treat Tajik model improvement as a separate future initiative after the main spec-alignment rewrite is complete.

## Future Backlog Items

- Re-evaluate Tajik transcription quality across multilingual Whisper model variants.
- Decide whether Tajik requires a dedicated model path, a tuned multilingual default, or archive-specific routing heuristics.
- If Tajik-specific logic is introduced later, define it explicitly in `specs.md` before treating it as product contract.
- Add benchmark and quality-comparison notes for `large-v3`, `medium`, `small`, and any Tajik-specialized candidates.

## Done Criteria For This Backlog

- The main rewrite is considered complete when the code matches `specs.md` even if Tajik quality research is still ongoing.
- Tajik-special handling should remain a tracked follow-up, not an unspoken implementation exception.
