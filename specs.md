# Audio Transcription CLI Specification

## Purpose

Build a local offline CLI transcription tool for the archive system that wraps `whisper.cpp` and exposes a stable, simple interface for archive pipelines.

The archive system should not need to understand `whisper.cpp` internals, model quirks, multilingual behavior, or output parsing. This CLI should own that complexity.

## Primary Goal

Transcribe archival audio with best-available accuracy for v1, with first-class support for:

- English (`en`)
- Tajik (`tg`)
- Russian (`ru`)

The tool must be suitable for deterministic pipeline execution inside an automated archival worker environment.

## Non-Goals For V1

- No HTTP server
- No interactive UI
- No speaker diarization as a required feature
- No translation workflow
- No cloud dependency
- No model training or fine-tuning
- No database integration
- No direct archive object management

## Execution Model

- Local command-line binary
- Offline operation
- Invoked by archive worker processes
- Reads local input file(s)
- Writes local output files
- Returns machine-usable exit codes
- Emits machine-readable metadata

## Underlying Engine

- Must use `whisper.cpp`
- Must support a configurable path to:
  - `whisper-cli` binary
  - Whisper model file
- Must support full multilingual Whisper models
- V1 recommended production model:
  - full non-quantized `large-v3`
- Tool must not assume English-only `.en` models

## Supported Input

- Single audio input file per invocation
- Input may be any supported source audio format, but v1 must always normalize internally with `ffmpeg` before transcription
- V1 supported practical source formats should include at least:
  - `.wav`
  - `.mp3`
  - `.flac`
  - `.m4a`
  - `.aiff`
- The tool should treat normalization as an internal implementation detail

## Normalization Requirements

The tool must:

- normalize source audio before transcription
- use `ffmpeg`
- produce mono, 16 kHz, 16-bit PCM WAV for inference input
- use deterministic normalization settings
- clean up temporary normalized files after success/failure unless debug retention is explicitly requested

Recommended normalized form:

- sample rate: `16000`
- channels: `1`
- codec: `pcm_s16le`

## Language Requirements

The tool must support these v1 language modes:

- `explicit`
  - caller passes a language hint/code
  - supported v1 explicit values: `en`, `tg`, `ru`
  - tool forces that language into transcription
- `auto`
  - tool lets Whisper detect language

Recommended v1 behavior:

- if caller provides known language, use explicit mode
- if caller does not provide language, use auto-detect

Future optional behavior:

- `auto-constrained`
  - tool auto-detects, but only within allowed set `en|tg|ru`
  - this is not a required v1 feature

The tool should report:

- requested language mode
- requested language code, if any
- detected language code, if available
- final language actually used for decode

## Multilingual Logic Requirements

Because Tajik is lower-resource and may mix with Russian, the tool should include specialized multilingual behavior.

V1 expectations:

- support explicit decode in `tg`, `ru`, and `en`
- support auto-detect fallback
- support preserving original spoken language transcription, not translation
- do not translate non-English speech into English
- expose heuristic warning signals when language certainty or transcript stability appears weak
- allow future insertion of archive-specific heuristics without breaking CLI contract

Desired specialized logic:

- if explicit language is supplied, prefer it over auto-detect
- if explicit language is absent, detect language and report it
- if language detection appears ambiguous between Tajik and Russian, emit warning metadata
- if output appears unstable or low quality based on wrapper-side heuristics, emit warning metadata rather than silently masking it

## Accuracy Priority

The tool must optimize for transcription accuracy over speed by default.

Default v1 assumptions:

- model: multilingual `large-v3`
- quantized models are optional but not default
- turbo models are optional but not default
- no translation task
- transcription task only

## Command Interface

The CLI should expose one main transcription command.

Recommended shape:

```bash
archive-transcribe \
  --input /path/to/audio.ext \
  --output-dir /path/to/out \
  --model /path/to/ggml-large-v3.bin \
  --whisper-bin /path/to/whisper-cli \
  --language tg
```

Recommended flags:

Required:

- `--input`
- `--output-dir`
- `--model`

Optional:

- `--whisper-bin`
- `--ffmpeg-bin`
- `--language` (`en|tg|ru`)
- `--language-mode` (`explicit|auto`)
- `--allowed-languages` (`en,tg,ru`) for future optional `auto-constrained` behavior
- `--threads`
- `--beam-size`
- `--temperature`
- `--vad`
- `--vad-model`
- `--keep-temp`
- `--overwrite`
- `--json-pretty`
- `--timeout-seconds`
- `--log-format` (`text|json`)
- `--verbose`

Optional but useful:

- `--job-id`
- `--object-id`
- `--source-id`

These IDs are only for logging/traceability, not business logic.

## Outputs

The CLI must write deterministic outputs into the provided output directory.

- If `--output-dir` does not exist, the CLI should create it.
- Extra files are allowed in the output directory, but callers must only rely on the required contract files listed below.
- If any required output file already exists and `--overwrite` is not set, the CLI must fail before starting final output writes.

Required outputs:

- `transcript_v1.txt`
- `transcript_v1.json`
- `run_v1.json`

Optional output if enabled:

- normalized temp audio retained for debugging
- raw engine output capture

## Plain Text Output Requirements

`transcript_v1.txt`:

- plain UTF-8 text
- final assembled transcript in source language
- preserve the original script exactly as produced by transcription output; do not transliterate
- normalized line endings
- no ANSI control codes
- no timestamps embedded in body text
- must end with a trailing newline
- for genuine no-speech audio, the file must contain exactly `[NO SPEECH DETECTED]` followed by a trailing newline
- suitable for human reading and indexing

## Structured JSON Output Requirements

`transcript_v1.json` should contain:

- top-level transcript text
- language metadata
- segment list
- timing metadata
- engine metadata
- warnings
- optional no-speech indicator

Recommended schema:

```json
{
  "schema_version": "1.0",
  "status": "completed",
  "task": "transcribe",
  "text": "...",
  "no_speech_detected": false,
  "language": {
    "requested": "tg",
    "detected": "tg",
    "used": "tg",
    "mode": "explicit"
  },
  "engine": {
    "name": "whisper.cpp",
    "binary": "/path/to/whisper-cli",
    "model": "/path/to/ggml-large-v3.bin",
    "model_family": "whisper",
    "model_variant": "large-v3"
  },
  "audio": {
    "source_path": "/path/to/input.m4a",
    "normalized_format": "wav",
    "sample_rate_hz": 16000,
    "channels": 1,
    "duration_ms": 123456
  },
  "segments": [
    {
      "index": 0,
      "start_ms": 0,
      "end_ms": 2140,
      "text": "..."
    }
  ],
  "warnings": [
    {
      "code": "LANGUAGE_AMBIGUOUS",
      "message": "Detection may be ambiguous between tg and ru"
    }
  ],
  "timing": {
    "started_at": "2026-03-19T20:00:00Z",
    "completed_at": "2026-03-19T20:03:12Z",
    "runtime_ms": 192000
  }
}
```

## Run Metadata Requirements

`run_v1.json` should contain operational metadata for pipeline debugging.

Recommended contents:

- CLI version
- invocation parameters actually used
- resolved binary paths
- model path
- normalization settings
- execution durations
- stderr snippets if non-fatal warnings occurred
- output file list
- success/failure status
- error details if failed

This file is for observability and troubleshooting.

If the output directory is writable, `run_v1.json` must be written on both success and failure.

## Segment Requirements

Structured output must include segment timestamps.

V1 minimum:

- segment index
- start time in ms
- end time in ms
- text

If available from engine/runtime, may also include:

- avg logprob
- no-speech probability
- heuristic warning or quality proxy fields
- token count

But these are optional in v1.

## Exit Codes

The tool must use stable non-zero exit codes.

Recommended:

- `0` success
- `1` generic internal failure
- `2` invalid arguments
- `3` input file missing/unreadable
- `4` output directory not writable
- `5` `ffmpeg` missing or normalization failed
- `6` `whisper.cpp` missing or invocation failed
- `7` model missing/unreadable/incompatible
- `8` transcription failed
- `9` output validation failed
- `10` timeout exceeded

## Stderr / Stdout Contract

- `stdout`
  - reserved for machine-readable success summary if needed
  - ideally minimal
- `stderr`
  - human-readable errors/logging
  - must not be the only source of machine-critical result data

Recommended:

- final machine contract is output files + exit code
- not stdout parsing

If JSON logs are enabled, each log line should be a JSON object.

## Validation Requirements

On success, the tool must validate that:

- `transcript_v1.txt` exists and is non-empty
- `transcript_v1.json` exists and is valid JSON
- `run_v1.json` exists and is valid JSON
- segment timestamps are monotonic and non-negative
- language fields are internally consistent
- `transcript_v1.txt` ends with a trailing newline

For no-speech cases:

- the tool must still succeed
- `transcript_v1.txt` must contain exactly `[NO SPEECH DETECTED]` followed by a trailing newline
- `transcript_v1.json` must explicitly indicate the no-speech condition

For non-no-speech cases:

- `transcript_v1.txt` must contain actual transcript text, not marker text

## Failure Behavior

On failure, the tool must:

- return non-zero exit code
- write a machine-readable failure record if possible
- not leave partial final outputs with success filenames unless clearly marked invalid
- clean temp files by default

Recommended:

- write `run_v1.json` even on failure, with:
  - `status: "failed"`
  - `error.code`
  - `error.message`

If `--overwrite` is set, final required outputs must be replaced atomically after successful generation and validation.

## Determinism Expectations

The tool should be as deterministic as practical for pipeline use.

That means:

- fixed normalization settings
- fixed default decode settings
- stable output filenames
- stable JSON schema
- explicit version field in outputs

Bit-for-bit determinism is not required, but behavior should be operationally stable across runs with same inputs and config.

The specification requires deterministic file names, schemas, normalization settings, and wrapper behavior, but does not require identical transcript text across different hardware, builds, or engine versions.

## Logging Requirements

Must support:

- concise default logs
- verbose mode
- optional JSON log mode

Logs should include:

- input path
- resolved model
- language mode
- detected/used language
- normalization step start/end
- transcription start/end
- output write/validation
- warnings/errors

Logs must not include transcript text by default.

## Performance / Resource Expectations

The tool should:

- support long audio
- avoid loading the entire archive system into memory
- expose thread configuration
- avoid hidden network calls
- document approximate memory needs by model

CLI dev team should document expected resource profiles at least for:

- `large-v3`
- `medium`
- `small`

## Model Support Requirements

The tool must support configurable model paths.

V1 should officially support:

- `large-v3`
- `medium`
- `small`

V1 should reject unsupported `.en` models when caller requests non-English languages.

Recommended behavior:

- if model appears English-only and language is `tg` or `ru`, fail fast with clear error
- if model appears English-only and language mode is auto, warn or fail based on strictness setting; recommended default is fail

## Quantization Support

Optional in v1, but if supported:

- tool must record quantization in metadata
- tool must not present quantized models as accuracy-equivalent to full models
- production default remains non-quantized `large-v3`

## Turbo Support

Optional in v1, but if supported:

- tool must record turbo model usage in metadata
- should document that turbo is speed-optimized, not best-accuracy default

## VAD Support

VAD is out of required v1 scope and should be deferred to v1.1.

If implemented in a later version:

- must be off by default unless proven beneficial for archive material
- must be configurable
- must record VAD usage and model in metadata
- must not silently drop content without surfacing segmentation decisions

## Archive-System Integration Requirements

The archive system needs this tool to behave like a stable black box.

The archive system needs:

- one input audio file path
- one output directory
- optional language hint
- success/failure
- deterministic output filenames
- machine-readable metadata

The tool should not:

- write into archive object paths on its own unless instructed
- create marker files like `TRANSCRIPT_DONE`
- manage DB state
- manage backend sync
- rename archive object structures

Those responsibilities remain with the archive system.

## Versioning Requirements

The tool must version:

- CLI release version
- output schema version
- transcript format version

Recommended:

- CLI semver, e.g. `1.0.0`
- output schema version `1.0`
- output filename version suffix `v1`

## Security / Privacy Requirements

Because archive material may be sensitive:

- no network access required during runtime
- no telemetry by default
- no cloud inference fallback
- no uploading or remote logging
- local filesystem only

## Test Requirements For CLI Dev Team

The CLI team should test:

- English explicit transcription
- Russian explicit transcription
- Tajik explicit transcription
- auto-detect across `en`, `ru`, `tg`
- mixed/ambiguous Tajik-Russian material
- long audio files
- empty/no-speech audio
- corrupted input file
- missing model
- English-only model accidentally used for Tajik/Russian
- deterministic output schema validation

They should also benchmark:

- `large-v3`
- `medium`
- `small`

on representative archive audio.

## Recommended Default Configuration For Our Use Case

- engine: `whisper.cpp`
- model: full multilingual `large-v3`
- task: transcription
- normalization: mono 16 kHz PCM WAV
- language mode:
  - explicit when catalog metadata exists
  - auto otherwise
- supported explicit languages in v1:
  - `en`
  - `tg`
  - `ru`
- output files:
  - `transcript_v1.txt`
  - `transcript_v1.json`
  - `run_v1.json`

## Open Questions The CLI Team Should Confirm Early

- exact `whisper.cpp` flags and output modes they will standardize on
- whether they will parse segment data from native output or post-process text/timestamps
- whether VAD ships in v1 or v1.1
- whether constrained auto-detection among `en|tg|ru` is implemented in v1
- whether confidence proxies are exposed in JSON

## Bottom-Line Requirement

We need a robust offline CLI that turns:

- audio input
- optional language hint
- model path

into:

- transcript text
- transcript JSON with timestamps and language metadata
- operational run metadata

with stable behavior suitable for automated archival pipelines.
