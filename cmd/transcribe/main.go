package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"transcribe-go/internal/apperr"
	"transcribe-go/internal/config"
	"transcribe-go/internal/merge"
	"transcribe-go/internal/output"
	"transcribe-go/internal/splitter"
	"transcribe-go/internal/utils"
	"transcribe-go/internal/whisper"
	"transcribe-go/internal/worker"
)

const (
	cliVersion                  = "dev"
	defaultChunkSize            = "15m"
	defaultPromptLength         = 250
	defaultLanguageModeExplicit = "explicit"
	defaultLanguageModeAuto     = "auto"
	defaultLogFormatText        = "text"
	defaultLogFormatJSON        = "json"
)

func main() {
	log.SetFlags(0)

	startedAt := time.Now().UTC()
	cfg, err := parseConfig(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(apperr.ExitCode(err))
	}
	paths := output.RequiredPaths(cfg.OutputDir)
	utils.ConfigureLogging(cfg.LogFormat, cfg.Verbose)
	utils.SetCommandTimeout(time.Duration(cfg.TimeoutSeconds) * time.Second)
	utils.LogVerbose("CLI", fmt.Sprintf("Resolved binaries whisper=%s ffmpeg=%s ffprobe=%s", cfg.WhisperBin, cfg.FFmpegBin, cfg.FFProbeBin))

	err = run(cfg, startedAt, paths)
	completedAt := time.Now().UTC()
	if writeErr := writeRunMetadata(cfg, paths, startedAt, completedAt, err); writeErr != nil {
		fmt.Fprintf(os.Stderr, "%v\n", writeErr)
		os.Exit(apperr.ExitCode(writeErr))
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(apperr.ExitCode(err))
	}
}

func parseConfig(args []string) (config.Config, error) {
	fs := flag.NewFlagSet("transcribe", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	input := fs.String("input", "", "Path to input audio file")
	outputDir := fs.String("output-dir", "", "Directory for deterministic output files")
	model := fs.String("model", "", "Model reference or local model path")
	whisperBin := fs.String("whisper-bin", "", "Path to the whisper.cpp binary")
	ffmpegBin := fs.String("ffmpeg-bin", "", "Path to the ffmpeg binary")
	language := fs.String("language", "", "Explicit language code: en, tg, or ru")
	languageMode := fs.String("language-mode", "", "Language mode: explicit or auto")
	allowedLanguages := fs.String("allowed-languages", "", "Comma-separated allowed languages")
	threads := fs.Int("threads", 0, "Number of transcription worker threads")
	beamSize := fs.Int("beam-size", 0, "Beam size for whisper.cpp decoding")
	temperature := fs.Float64("temperature", 0, "Temperature for whisper.cpp decoding")
	vad := fs.Bool("vad", false, "Enable VAD")
	vadModel := fs.String("vad-model", "", "Path or reference for a VAD model")
	keepTemp := fs.Bool("keep-temp", false, "Keep temporary working files")
	overwrite := fs.Bool("overwrite", false, "Overwrite required outputs if they already exist")
	jsonPretty := fs.Bool("json-pretty", false, "Pretty-print JSON outputs")
	timeoutSeconds := fs.Int("timeout-seconds", 0, "Global timeout in seconds")
	logFormat := fs.String("log-format", defaultLogFormatText, "Log format: text or json")
	verbose := fs.Bool("verbose", false, "Enable verbose logging")
	jobID := fs.String("job-id", "", "Job identifier for traceability")
	objectID := fs.String("object-id", "", "Object identifier for traceability")
	sourceID := fs.String("source-id", "", "Source identifier for traceability")

	if err := fs.Parse(args); err != nil {
		return config.Config{}, apperr.Wrap(apperr.CodeInvalidArguments, err, "parse flags")
	}
	if fs.NArg() != 0 {
		return config.Config{}, apperr.New(apperr.CodeInvalidArguments, fmt.Sprintf("unexpected positional arguments: %s", strings.Join(fs.Args(), " ")))
	}

	if strings.TrimSpace(*input) == "" || strings.TrimSpace(*outputDir) == "" || strings.TrimSpace(*model) == "" {
		return config.Config{}, apperr.New(apperr.CodeInvalidArguments, "--input, --output-dir, and --model are required")
	}

	resolvedInput, err := filepath.Abs(*input)
	if err != nil {
		return config.Config{}, apperr.Wrap(apperr.CodeInvalidArguments, err, "resolve input path")
	}
	resolvedOutputDir, err := filepath.Abs(*outputDir)
	if err != nil {
		return config.Config{}, apperr.Wrap(apperr.CodeInvalidArguments, err, "resolve output directory")
	}

	if _, err := os.Stat(resolvedInput); err != nil {
		return config.Config{}, apperr.New(apperr.CodeInputMissing, fmt.Sprintf("input file not found: %s", resolvedInput))
	}
	if err := utils.EnsureDir(resolvedOutputDir); err != nil {
		return config.Config{}, apperr.Wrap(apperr.CodeOutputNotWritable, err, "create output directory")
	}

	resolvedModelDir, err := resolveModelDir()
	if err != nil {
		return config.Config{}, err
	}

	resolvedWhisperBin, err := resolveWhisperBin(*whisperBin)
	if err != nil {
		return config.Config{}, err
	}
	resolvedFFmpegBin, resolvedFFProbeBin, err := resolveFFmpegTools(*ffmpegBin)
	if err != nil {
		return config.Config{}, err
	}

	logValue := strings.TrimSpace(strings.ToLower(*logFormat))
	if logValue == "" {
		logValue = defaultLogFormatText
	}
	if logValue != defaultLogFormatText && logValue != defaultLogFormatJSON {
		return config.Config{}, apperr.New(apperr.CodeInvalidArguments, fmt.Sprintf("--log-format must be one of: %s, %s", defaultLogFormatText, defaultLogFormatJSON))
	}

	languageValue := whisper.NormalizeLanguage(*language)
	modeValue, err := resolveLanguageMode(*languageMode, languageValue)
	if err != nil {
		return config.Config{}, err
	}
	allowedValues, err := parseAllowedLanguages(*allowedLanguages)
	if err != nil {
		return config.Config{}, err
	}

	if languageValue != "" && !isSupportedLanguage(languageValue) {
		return config.Config{}, apperr.New(apperr.CodeInvalidArguments, "--language must be one of: en, tg, ru")
	}
	if *threads < 0 {
		return config.Config{}, apperr.New(apperr.CodeInvalidArguments, "--threads must be zero or positive")
	}
	if *beamSize < 0 {
		return config.Config{}, apperr.New(apperr.CodeInvalidArguments, "--beam-size must be zero or positive")
	}
	if *temperature < 0 {
		return config.Config{}, apperr.New(apperr.CodeInvalidArguments, "--temperature must be zero or positive")
	}
	if *timeoutSeconds < 0 {
		return config.Config{}, apperr.New(apperr.CodeInvalidArguments, "--timeout-seconds must be zero or positive")
	}

	workerCount := *threads
	if workerCount == 0 {
		workerCount = runtime.NumCPU()
		if workerCount < 1 {
			workerCount = 1
		}
	}

	chunkSizeSeconds, err := utils.ParseDuration(defaultChunkSize)
	if err != nil {
		return config.Config{}, apperr.Wrap(apperr.CodeInternal, err, "parse default chunk size")
	}

	if err := checkDependencies(resolvedFFmpegBin, resolvedFFProbeBin); err != nil {
		return config.Config{}, err
	}

	return config.Config{
		InputPath:               resolvedInput,
		OutputDir:               resolvedOutputDir,
		Model:                   strings.TrimSpace(*model),
		WhisperBin:              resolvedWhisperBin,
		FFmpegBin:               resolvedFFmpegBin,
		FFProbeBin:              resolvedFFProbeBin,
		Lang:                    languageValue,
		LanguageMode:            modeValue,
		AllowedLanguages:        allowedValues,
		BeamSize:                *beamSize,
		Temperature:             *temperature,
		VADModel:                strings.TrimSpace(*vadModel),
		KeepTemp:                *keepTemp,
		Overwrite:               *overwrite,
		JSONPretty:              *jsonPretty,
		TimeoutSeconds:          *timeoutSeconds,
		LogFormat:               logValue,
		Verbose:                 *verbose,
		JobID:                   strings.TrimSpace(*jobID),
		ObjectID:                strings.TrimSpace(*objectID),
		SourceID:                strings.TrimSpace(*sourceID),
		ChunkSizeSeconds:        chunkSizeSeconds,
		Concurrency:             workerCount,
		ModelDir:                resolvedModelDir,
		MaxLen:                  0,
		MaxContext:              0,
		AudioCtx:                0,
		VAD:                     *vad,
		VADMaxSpeechDurationSec: 0,
		NoFlashAttn:             false,
		NoGPU:                   false,
		SilenceNoiseDB:          -30,
		SilenceMinDuration:      0.5,
		MaxChunkDuration:        0,
		OverlapSeconds:          0,
		CarryPrompt:             false,
		PromptLength:            defaultPromptLength,
	}, nil
}

func resolveModelDir() (string, error) {
	if env := os.Getenv("TRANSCRIBE_MODEL_DIR"); env != "" {
		return env, nil
	}
	cacheDir, err := utils.DefaultCacheDir()
	if err != nil {
		return "", apperr.Wrap(apperr.CodeModelFailure, err, "resolve model cache directory")
	}
	return cacheDir, nil
}

func resolveWhisperBin(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		path, err := whisper.EnsureWhisperBin()
		if err != nil {
			return "", apperr.Wrap(apperr.CodeWhisperFailure, err, "resolve whisper binary")
		}
		return path, nil
	}
	path, err := filepath.Abs(trimmed)
	if err != nil {
		return "", apperr.Wrap(apperr.CodeWhisperFailure, err, "resolve whisper binary path")
	}
	if _, err := os.Stat(path); err != nil {
		return "", apperr.New(apperr.CodeWhisperFailure, fmt.Sprintf("whisper binary not found: %s", path))
	}
	return path, nil
}

func resolveFFmpegTools(value string) (string, string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		ffmpegPath, err := exec.LookPath("ffmpeg")
		if err != nil {
			return "", "", apperr.New(apperr.CodeFFmpegFailure, "ffmpeg binary not found in PATH")
		}
		ffprobePath, err := exec.LookPath("ffprobe")
		if err != nil {
			return "", "", apperr.New(apperr.CodeFFmpegFailure, "ffprobe binary not found in PATH")
		}
		return ffmpegPath, ffprobePath, nil
	}

	ffmpegPath, err := filepath.Abs(trimmed)
	if err != nil {
		return "", "", apperr.Wrap(apperr.CodeFFmpegFailure, err, "resolve ffmpeg binary path")
	}
	if _, err := os.Stat(ffmpegPath); err != nil {
		return "", "", apperr.New(apperr.CodeFFmpegFailure, fmt.Sprintf("ffmpeg binary not found: %s", ffmpegPath))
	}

	ffprobePath := filepath.Join(filepath.Dir(ffmpegPath), "ffprobe")
	if _, err := os.Stat(ffprobePath); err != nil {
		resolvedFFProbe, lookupErr := exec.LookPath("ffprobe")
		if lookupErr != nil {
			return "", "", apperr.New(apperr.CodeFFmpegFailure, "ffprobe binary not found alongside ffmpeg-bin or in PATH")
		}
		ffprobePath = resolvedFFProbe
	}

	return ffmpegPath, ffprobePath, nil
}

func resolveLanguageMode(value string, language string) (string, error) {
	mode := strings.TrimSpace(strings.ToLower(value))
	if language != "" {
		if mode == "" || mode == defaultLanguageModeAuto {
			return defaultLanguageModeExplicit, nil
		}
	}
	if mode == "" {
		return defaultLanguageModeAuto, nil
	}
	if mode != defaultLanguageModeExplicit && mode != defaultLanguageModeAuto {
		return "", apperr.New(apperr.CodeInvalidArguments, fmt.Sprintf("--language-mode must be one of: %s, %s", defaultLanguageModeExplicit, defaultLanguageModeAuto))
	}
	if mode == defaultLanguageModeExplicit && language == "" {
		return "", apperr.New(apperr.CodeInvalidArguments, "--language-mode=explicit requires --language")
	}
	return mode, nil
}

func parseAllowedLanguages(value string) ([]string, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	parts := strings.Split(value, ",")
	allowed := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		lang := strings.TrimSpace(strings.ToLower(part))
		if lang == "" {
			continue
		}
		if !isSupportedLanguage(lang) {
			return nil, apperr.New(apperr.CodeInvalidArguments, "--allowed-languages may only contain: en, tg, ru")
		}
		if _, ok := seen[lang]; ok {
			continue
		}
		seen[lang] = struct{}{}
		allowed = append(allowed, lang)
	}
	if len(allowed) == 0 {
		return nil, apperr.New(apperr.CodeInvalidArguments, "--allowed-languages must include at least one supported language")
	}
	return allowed, nil
}

func isSupportedLanguage(value string) bool {
	switch value {
	case "en", "tg", "ru":
		return true
	default:
		return false
	}
}

func checkDependencies(ffmpegBin string, ffprobeBin string) error {
	missing := make([]string, 0, 2)
	for _, tool := range []struct {
		name string
		path string
	}{
		{name: "ffmpeg", path: ffmpegBin},
		{name: "ffprobe", path: ffprobeBin},
	} {
		if strings.TrimSpace(tool.path) == "" {
			missing = append(missing, tool.name)
			continue
		}
		if _, err := os.Stat(tool.path); err != nil {
			missing = append(missing, tool.name)
		}
	}
	if len(missing) > 0 {
		return apperr.New(apperr.CodeFFmpegFailure, fmt.Sprintf("missing dependencies: %s", strings.Join(missing, ", ")))
	}
	return nil
}

func run(cfg config.Config, startedAt time.Time, paths output.Paths) error {
	utils.LogStage("CLI", "Preparing transcription")
	if err := output.CheckRequiredOutputs(paths, cfg.Overwrite); err != nil {
		return apperr.Wrap(apperr.CodeOutputValidation, err, "preflight output check")
	}
	staged := output.RequiredStagedPaths(paths)
	defer output.CleanupStagedOutputs(staged)
	workDir := filepath.Join(cfg.OutputDir, ".transcribe-work")
	defer func() {
		if err := splitter.CleanupWorkDir(workDir, cfg.KeepTemp); err != nil {
			utils.LogStage("CLEANUP", fmt.Sprintf("Failed to remove temp files: %v", err))
		}
	}()

	modelPath, err := whisper.EnsureModel(cfg.Model, cfg.Lang, cfg.ModelDir, "")
	if err != nil {
		return apperr.Wrap(apperr.CodeModelFailure, err, "resolve model")
	}
	if err := whisper.ValidateModelLanguage(modelPath, cfg.Lang, cfg.LanguageMode == defaultLanguageModeAuto); err != nil {
		return apperr.Wrap(apperr.CodeModelFailure, err, "validate model language compatibility")
	}
	modelLabel := whisper.ModelVariant(cfg.Model, modelPath)
	utils.LogStage("MODEL", fmt.Sprintf("Using model %s", modelLabel))
	utils.LogVerbose("MODEL", fmt.Sprintf("Resolved model path %s", modelPath))

	useGPU := whisper.DetectGPU()
	if cfg.NoGPU {
		useGPU = false
	}
	if useGPU {
		utils.LogStage("WORKER", "GPU detected")
	} else {
		utils.LogStage("WORKER", "Using CPU fallback")
	}

	var maxDuration *float64
	if cfg.MaxChunkDuration > 0 {
		maxDuration = &cfg.MaxChunkDuration
	}
	normalizedInput, err := splitter.NormalizeAudio(cfg.InputPath, workDir, cfg.FFmpegBin)
	if err != nil {
		return apperr.Wrap(apperr.CodeFFmpegFailure, err, "normalize input audio")
	}
	utils.LogVerbose("NORMALIZE", fmt.Sprintf("Normalized audio path %s", normalizedInput))
	chunks, err := splitter.ExtractChunks(
		normalizedInput,
		workDir,
		cfg.ChunkSizeSeconds,
		cfg.SilenceNoiseDB,
		cfg.SilenceMinDuration,
		maxDuration,
		cfg.OverlapSeconds,
		cfg.FFmpegBin,
		cfg.FFProbeBin,
	)
	if err != nil {
		return apperr.Wrap(apperr.CodeFFmpegFailure, err, "extract audio chunks")
	}

	results, err := worker.TranscribeChunks(chunks, worker.Options{
		WhisperBin:              cfg.WhisperBin,
		ModelPath:               modelPath,
		Language:                cfg.Lang,
		UseGPU:                  useGPU,
		MaxLen:                  cfg.MaxLen,
		MaxContext:              cfg.MaxContext,
		AudioCtx:                cfg.AudioCtx,
		VAD:                     cfg.VAD,
		VADMaxSpeechDurationSec: cfg.VADMaxSpeechDurationSec,
		NoFlashAttn:             cfg.NoFlashAttn,
		CarryPrompt:             cfg.CarryPrompt,
		PromptLength:            cfg.PromptLength,
		OutputDir:               filepath.Join(workDir, "whisper"),
		Concurrency:             cfg.Concurrency,
	})
	if err != nil {
		return apperr.Wrap(apperr.CodeWhisperFailure, err, "transcribe chunks")
	}

	detectedLanguage := cfg.Lang
	if detectedLanguage == "" {
		for _, result := range results {
			if result.Language != "" {
				detectedLanguage = result.Language
				break
			}
		}
	}

	totalDuration, err := splitter.GetMediaDuration(normalizedInput, cfg.FFProbeBin)
	if err != nil {
		return apperr.Wrap(apperr.CodeFFmpegFailure, err, "read input duration")
	}
	metadata, segments, text := merge.MergeResults(results, totalDuration, modelLabel, detectedLanguage)
	completedAt := time.Now().UTC()
	transcriptPayload := output.BuildTranscriptPayload(
		metadata,
		segments,
		text,
		cfg.Lang,
		cfg.LanguageMode,
		cfg.WhisperBin,
		modelPath,
		cfg.InputPath,
		startedAt,
		completedAt,
	)
	textOutput := output.NoSpeechText(text)
	runPayload := buildRunPayload(cfg, startedAt, completedAt, nil, modelPath)

	if _, err := output.WriteTXT(staged.TranscriptTXT, textOutput); err != nil {
		return apperr.Wrap(apperr.CodeOutputValidation, err, "write transcript text output")
	}
	if _, err := output.WriteTranscriptJSON(staged.TranscriptJSON, transcriptPayload, cfg.JSONPretty); err != nil {
		return apperr.Wrap(apperr.CodeOutputValidation, err, "write transcript json output")
	}
	if _, err := output.WriteRunJSON(staged.RunJSON, runPayload, cfg.JSONPretty); err != nil {
		return apperr.Wrap(apperr.CodeOutputValidation, err, "write run metadata output")
	}
	if err := output.ValidateSuccessOutputs(output.Paths{
		TranscriptTXT:  staged.TranscriptTXT,
		TranscriptJSON: staged.TranscriptJSON,
		RunJSON:        staged.RunJSON,
	}, transcriptPayload, runPayload); err != nil {
		return apperr.Wrap(apperr.CodeOutputValidation, err, "validate staged outputs")
	}
	if err := output.PromoteStagedOutputs(staged, paths); err != nil {
		return apperr.Wrap(apperr.CodeOutputValidation, err, "promote staged outputs")
	}
	if _, err := output.WriteSRT(paths.RawSRT, segments); err != nil {
		return apperr.Wrap(apperr.CodeOutputValidation, err, "write optional srt output")
	}
	utils.LogStage("CLI", "Done")
	return nil
}

func writeRunMetadata(cfg config.Config, paths output.Paths, startedAt time.Time, completedAt time.Time, runErr error) error {
	if strings.TrimSpace(cfg.OutputDir) == "" {
		return nil
	}
	if err := utils.EnsureDir(cfg.OutputDir); err != nil {
		if runErr != nil {
			return runErr
		}
		return apperr.Wrap(apperr.CodeOutputNotWritable, err, "prepare output directory for run metadata")
	}
	if runErr != nil && !cfg.Overwrite {
		if _, err := os.Stat(paths.RunJSON); err == nil {
			return nil
		}
	}

	modelPath := strings.TrimSpace(cfg.Model)
	if _, err := os.Stat(modelPath); err != nil {
		modelPath = ""
	}

	payload := buildRunPayload(cfg, startedAt, completedAt, runErr, modelPath)

	if _, err := output.WriteRunJSON(paths.RunJSON, payload, cfg.JSONPretty); err != nil {
		if runErr != nil {
			return apperr.Wrap(apperr.CodeOutputValidation, err, "write run metadata after failure")
		}
		return apperr.Wrap(apperr.CodeOutputValidation, err, "write run metadata")
	}
	return nil
}

func buildRunPayload(cfg config.Config, startedAt time.Time, completedAt time.Time, runErr error, modelPath string) output.RunPayload {
	payload := output.RunPayload{
		SchemaVersion: "1.0",
		Status:        runStatus(runErr),
		CLI: output.RunCLI{
			Version: cliVersion,
			Task:    "transcribe",
		},
		Invocation: map[string]any{
			"input":             cfg.InputPath,
			"output_dir":        cfg.OutputDir,
			"model":             cfg.Model,
			"language":          cfg.Lang,
			"language_mode":     cfg.LanguageMode,
			"allowed_languages": cfg.AllowedLanguages,
			"threads":           cfg.Concurrency,
			"beam_size":         cfg.BeamSize,
			"temperature":       cfg.Temperature,
			"vad":               cfg.VAD,
			"vad_model":         cfg.VADModel,
			"keep_temp":         cfg.KeepTemp,
			"overwrite":         cfg.Overwrite,
			"json_pretty":       cfg.JSONPretty,
			"timeout_seconds":   cfg.TimeoutSeconds,
			"log_format":        cfg.LogFormat,
			"verbose":           cfg.Verbose,
		},
		ResolvedPaths: output.RunResolvedPaths{
			InputPath:  cfg.InputPath,
			OutputDir:  cfg.OutputDir,
			WhisperBin: cfg.WhisperBin,
			FFmpegBin:  cfg.FFmpegBin,
			FFprobeBin: cfg.FFProbeBin,
			ModelPath:  modelPath,
		},
		Normalization: output.RunNormalization{
			Format:       "wav",
			SampleRateHz: 16000,
			Channels:     1,
			Codec:        "pcm_s16le",
		},
		OutputFiles: outputFiles(runErr),
		Timing: output.TranscriptTiming{
			StartedAt:   startedAt.UTC().Format(time.RFC3339),
			CompletedAt: completedAt.UTC().Format(time.RFC3339),
			RuntimeMS:   int(completedAt.Sub(startedAt).Milliseconds()),
		},
		Metadata: buildRunMetadata(cfg),
	}
	if runErr != nil {
		payload.Error = &output.RunError{
			Code:    apperr.ExitCode(runErr),
			Message: runErr.Error(),
		}
	}
	return payload
}

func buildRunMetadata(cfg config.Config) map[string]string {
	metadata := map[string]string{}
	if cfg.JobID != "" {
		metadata["job_id"] = cfg.JobID
	}
	if cfg.ObjectID != "" {
		metadata["object_id"] = cfg.ObjectID
	}
	if cfg.SourceID != "" {
		metadata["source_id"] = cfg.SourceID
	}
	if len(metadata) == 0 {
		return nil
	}
	return metadata
}

func runStatus(err error) string {
	if err != nil {
		return "failed"
	}
	return "completed"
}

func outputFiles(runErr error) []string {
	files := []string{output.RunJSONName}
	if runErr == nil {
		files = append(files, output.TranscriptTXTName, output.TranscriptJSONName, output.RawSRTName)
	}
	return files
}
