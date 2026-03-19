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

	"transcribe-go/internal/config"
	"transcribe-go/internal/merge"
	"transcribe-go/internal/output"
	"transcribe-go/internal/splitter"
	"transcribe-go/internal/utils"
	"transcribe-go/internal/whisper"
	"transcribe-go/internal/worker"
)

func main() {
	log.SetFlags(log.Ltime)

	input := flag.String("input", "", "Path to input audio/video file")
	outDir := flag.String("out", "", "Output directory")
	model := flag.String("model", "large-v3", "Model size: tiny, base, small, medium, large-v3")
	modelPath := flag.String("model-path", "", "Explicit model file path")
	modelDir := flag.String("model-dir", "", "Model cache directory")
	lang := flag.String("lang", "auto", "Language code or auto")
	chunkSize := flag.String("chunk-size", "15m", "Target chunk size (e.g. 15m)")
	concurrency := flag.Int("concurrency", 0, "Max parallel workers")
	maxLen := flag.Int("max-len", 0, "Max segment length (chars)")
	maxContext := flag.Int("max-context", 0, "Max text context tokens")
	audioCtx := flag.Int("audio-ctx", 0, "Audio context size")
	vad := flag.Bool("vad", false, "Enable VAD splitting")
	vadMax := flag.Float64("vad-max-speech-duration-s", 0, "Max speech duration per VAD segment (seconds)")
	noFlash := flag.Bool("no-flash-attn", false, "Disable flash attention")
	noGPU := flag.Bool("no-gpu", false, "Disable GPU usage")
	overlap := flag.Float64("overlap", -1, "Audio overlap between chunks (seconds)")
	carryPrompt := flag.Bool("carry-prompt", false, "Carry previous chunk text as prompt")
	noCarryPrompt := flag.Bool("no-carry-prompt", false, "Disable prompt carry")
	promptLength := flag.Int("prompt-length", 250, "Prompt length in characters when carry is enabled")

	flag.Parse()

	if *input == "" || *outDir == "" {
		fmt.Println("--input and --out are required")
		os.Exit(1)
	}

	if *carryPrompt && *noCarryPrompt {
		fmt.Println("--carry-prompt and --no-carry-prompt are mutually exclusive")
		os.Exit(1)
	}

	if *promptLength <= 0 {
		fmt.Println("--prompt-length must be positive")
		os.Exit(1)
	}

	inputPath, _ := filepath.Abs(*input)
	outputDir, _ := filepath.Abs(*outDir)

	if _, err := os.Stat(inputPath); err != nil {
		fmt.Printf("Input file not found: %s\n", inputPath)
		os.Exit(1)
	}
	if err := utils.EnsureDir(outputDir); err != nil {
		fmt.Printf("Failed to create output dir: %v\n", err)
		os.Exit(1)
	}

	if *modelDir == "" {
		if env := os.Getenv("TRANSCRIBE_MODEL_DIR"); env != "" {
			*modelDir = env
		} else {
			cacheDir, err := utils.DefaultCacheDir()
			if err != nil {
				fmt.Printf("Failed to resolve cache dir: %v\n", err)
				os.Exit(1)
			}
			*modelDir = cacheDir
		}
	}

	whisperBin, err := whisper.EnsureWhisperBin()
	if err != nil {
		fmt.Printf("%v\n", err)
		os.Exit(1)
	}

	sizeSeconds, err := utils.ParseDuration(*chunkSize)
	if err != nil {
		fmt.Printf("Invalid chunk size: %v\n", err)
		os.Exit(1)
	}

	language := whisper.NormalizeLanguage(*lang)
	silenceNoise := -30
	silenceMin := 0.5
	maxDuration := 0.0
	overlapSeconds := *overlap
	carryPromptValue := *carryPrompt

	if language == "tg" {
		maxDuration = 25.0
		if sizeSeconds > maxDuration {
			sizeSeconds = maxDuration
		}
		silenceNoise = -35
		silenceMin = 0.3
		if *overlap < 0 {
			overlapSeconds = 5.0
		}
		if !*noCarryPrompt {
			carryPromptValue = true
		}
	}

	if *overlap >= 0 {
		overlapSeconds = *overlap
	}
	if overlapSeconds < 0 {
		overlapSeconds = 0
	}
	if maxDuration > 0 && overlapSeconds >= maxDuration {
		fmt.Println("--overlap must be smaller than the max chunk duration")
		os.Exit(1)
	}

	if *noCarryPrompt {
		carryPromptValue = false
	}

	if *concurrency == 0 {
		*concurrency = 1
		if count := runtime.NumCPU(); count > 0 {
			*concurrency = count
		}
	}

	if err := checkDependencies(); err != nil {
		fmt.Printf("%v\n", err)
		os.Exit(1)
	}

	config := config.Config{
		InputPath:               inputPath,
		OutputDir:               outputDir,
		Model:                   *model,
		ModelPath:               *modelPath,
		Lang:                    language,
		ChunkSizeSeconds:        sizeSeconds,
		Concurrency:             *concurrency,
		ModelDir:                *modelDir,
		WhisperBin:              whisperBin,
		MaxLen:                  *maxLen,
		MaxContext:              *maxContext,
		AudioCtx:                *audioCtx,
		VAD:                     *vad,
		VADMaxSpeechDurationSec: *vadMax,
		NoFlashAttn:             *noFlash,
		NoGPU:                   *noGPU,
		SilenceNoiseDB:          silenceNoise,
		SilenceMinDuration:      silenceMin,
		MaxChunkDuration:        maxDuration,
		OverlapSeconds:          overlapSeconds,
		CarryPrompt:             carryPromptValue,
		PromptLength:            *promptLength,
	}

	if err := run(config); err != nil {
		fmt.Printf("%v\n", err)
		os.Exit(1)
	}
}

func checkDependencies() error {
	missing := []string{}
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(name); err != nil {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing dependencies: %s", strings.Join(missing, ", "))
	}
	return nil
}

func run(cfg config.Config) error {
	utils.LogStage("CLI", "Preparing transcription")

	modelPath, err := whisper.EnsureModel(cfg.Model, cfg.Lang, cfg.ModelDir, cfg.ModelPath)
	if err != nil {
		return err
	}
	modelLabel := whisper.NormalizeModelName(cfg.Model)
	if cfg.Lang == "tg" {
		modelLabel = whisper.TajikModelRepo
	}
	utils.LogStage("MODEL", fmt.Sprintf("Using model %s", modelLabel))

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
	chunks, err := splitter.ExtractChunks(
		cfg.InputPath,
		cfg.OutputDir,
		cfg.ChunkSizeSeconds,
		cfg.SilenceNoiseDB,
		cfg.SilenceMinDuration,
		maxDuration,
		cfg.OverlapSeconds,
	)
	if err != nil {
		return err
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
		OutputDir:               filepath.Join(cfg.OutputDir, "whisper"),
		Concurrency:             cfg.Concurrency,
	})
	if err != nil {
		return err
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

	totalDuration, err := splitter.GetMediaDuration(cfg.InputPath)
	if err != nil {
		return err
	}
	metadata, segments, text := merge.MergeResults(results, totalDuration, modelLabel, detectedLanguage)

	base := strings.TrimSuffix(filepath.Base(cfg.InputPath), filepath.Ext(cfg.InputPath))
	if _, err := output.WriteTXT(cfg.OutputDir, base, text); err != nil {
		return err
	}
	if _, err := output.WriteJSON(cfg.OutputDir, base, metadata, segments); err != nil {
		return err
	}
	if _, err := output.WriteSRT(cfg.OutputDir, base, segments); err != nil {
		return err
	}
	utils.LogStage("CLI", "Done")
	return nil
}
