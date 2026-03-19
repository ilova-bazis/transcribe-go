# Phase 0 Checklist

This checklist freezes the spec-facing contract that Phase 1+ implementation work must follow.

## Public CLI Contract

- Required flags:
  - `--input`
  - `--output-dir`
  - `--model`
- Key optional flags for v1 planning:
  - `--whisper-bin`
  - `--ffmpeg-bin`
  - `--language`
  - `--language-mode`
  - `--allowed-languages`
  - `--threads`
  - `--beam-size`
  - `--temperature`
  - `--vad`
  - `--vad-model`
  - `--keep-temp`
  - `--overwrite`
  - `--json-pretty`
  - `--timeout-seconds`
  - `--log-format`
  - `--verbose`
  - `--job-id`
  - `--object-id`
  - `--source-id`
- No backward compatibility is required for old flag names.

## Language Contract

- Supported explicit languages:
  - `en`
  - `tg`
  - `ru`
- Supported modes:
  - `explicit`
  - `auto`
- If explicit language is supplied, it takes priority over auto-detect behavior.

## Output Contract

- Required final outputs:
  - `transcript_v1.txt`
  - `transcript_v1.json`
  - `run_v1.json`
- Output names must be deterministic.
- Existing required outputs must block the run unless overwrite is enabled.

## Failure Contract

- Stable exit codes are required.
- `run_v1.json` should be written on success and failure when possible.
- Partial success-named final outputs should not remain after failed runs.

## Runtime Contract

- Runtime behavior should remain local-first and offline-oriented.
- `whisper.cpp` is the required engine.
- `ffmpeg` normalization is required before transcription in the final implementation.

## Data Contract

- `transcript_v1.txt` must end with a trailing newline.
- `transcript_v1.json` and `run_v1.json` must be valid JSON with trailing newlines.
- JSON payloads should use stable snake_case fields.
- Segment timestamps must be monotonic and non-negative.

## Explicit Deferral Notes

- Tajik-specific model strategy is intentionally deferred to future research.
- The current rewrite should follow `docs/specs.md` as written.
