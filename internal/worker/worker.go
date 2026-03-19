package worker

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"transcribe-go/internal/config"
	"transcribe-go/internal/utils"
	"transcribe-go/internal/whisper"
)

type Options struct {
	WhisperBin              string
	ModelPath               string
	Language                string
	UseGPU                  bool
	MaxLen                  int
	MaxContext              int
	AudioCtx                int
	VAD                     bool
	VADMaxSpeechDurationSec float64
	NoFlashAttn             bool
	CarryPrompt             bool
	PromptLength            int
	OutputDir               string
	Concurrency             int
}

func TranscribeChunks(chunks []config.Chunk, opts Options) ([]config.ChunkResult, error) {
	if opts.CarryPrompt {
		utils.LogStage("WORKER", "Prompt carry enabled; running sequentially")
		sort.Slice(chunks, func(i, j int) bool {
			return chunks[i].Index < chunks[j].Index
		})
		results := make([]config.ChunkResult, 0, len(chunks))
		var prompt string
		for _, chunk := range chunks {
			result, err := processChunk(chunk, opts, prompt)
			if err != nil {
				return nil, err
			}
			results = append(results, result)
			prompt = buildPrompt(result.Text, opts.PromptLength)
		}
		return results, nil
	}

	if opts.Concurrency < 1 {
		opts.Concurrency = 1
	}
	utils.LogStage("WORKER", fmt.Sprintf("Starting transcription with %d workers", opts.Concurrency))
	jobs := make(chan config.Chunk)
	results := make(chan config.ChunkResult, len(chunks))
	errCh := make(chan error, 1)
	var wg sync.WaitGroup

	workerFn := func() {
		defer wg.Done()
		for chunk := range jobs {
			result, err := processChunk(chunk, opts, "")
			if err != nil {
				select {
				case errCh <- err:
				default:
				}
				continue
			}
			results <- result
		}
	}

	for i := 0; i < opts.Concurrency; i++ {
		wg.Add(1)
		go workerFn()
	}

	go func() {
		for _, chunk := range chunks {
			jobs <- chunk
		}
		close(jobs)
	}()

	wg.Wait()
	close(results)

	if len(errCh) > 0 {
		return nil, <-errCh
	}

	collected := make([]config.ChunkResult, 0, len(chunks))
	for result := range results {
		collected = append(collected, result)
	}
	return collected, nil
}

func processChunk(chunk config.Chunk, opts Options, prompt string) (config.ChunkResult, error) {
	chunkDir := filepathJoin(opts.OutputDir, fmt.Sprintf("chunk_%04d", chunk.Index))
	if err := utils.EnsureDir(chunkDir); err != nil {
		return config.ChunkResult{}, err
	}
	outputPrefix := filepathJoin(chunkDir, "whisper")

	env := map[string]string{
		"LANG":   "C.UTF-8",
		"LC_ALL": "C.UTF-8",
	}

	cmd := whisper.WhisperCommand(
		opts.WhisperBin,
		opts.ModelPath,
		chunk.Path,
		outputPrefix,
		opts.Language,
		opts.UseGPU,
		opts.MaxLen,
		opts.MaxContext,
		opts.AudioCtx,
		opts.VAD,
		opts.VADMaxSpeechDurationSec,
		opts.NoFlashAttn,
		prompt,
		opts.CarryPrompt,
	)
	stdout, stderr, err := utils.RunCommand(cmd, env)
	if err != nil {
		return config.ChunkResult{}, err
	}

	jsonPath := outputPrefix + ".json"
	data, err := utils.ReadJSON(jsonPath)
	if err != nil {
		_ = os.Remove(jsonPath)
		retryCmd := whisper.WhisperCommand(
			opts.WhisperBin,
			opts.ModelPath,
			chunk.Path,
			outputPrefix,
			opts.Language,
			false,
			opts.MaxLen,
			opts.MaxContext,
			opts.AudioCtx,
			opts.VAD,
			opts.VADMaxSpeechDurationSec,
			true,
			prompt,
			opts.CarryPrompt,
		)
		retryStdout, retryStderr, retryErr := utils.RunCommand(retryCmd, env)
		if retryErr != nil {
			return config.ChunkResult{}, retryErr
		}
		data, err = utils.ReadJSON(jsonPath)
		if err != nil {
			return config.ChunkResult{}, &utils.CommandError{
				Message: "whisper.cpp JSON output invalid after retry",
				Command: retryCmd,
				Stdout:  retryStdout + stdout,
				Stderr:  retryStderr + stderr,
			}
		}
	}

	segments, text := parseSegments(data)
	language := getLanguage(data)
	return config.ChunkResult{
		Chunk:    chunk,
		Segments: segments,
		Text:     text,
		Language: language,
	}, nil
}

func getLanguage(data map[string]any) string {
	if value, ok := data["language"].(string); ok {
		return value
	}
	if result, ok := data["result"].(map[string]any); ok {
		if value, ok := result["language"].(string); ok {
			return value
		}
	}
	return ""
}

func parseSegments(data map[string]any) ([]config.Segment, string) {
	segments := make([]config.Segment, 0)
	if raw, ok := data["segments"].([]any); ok {
		for _, entry := range raw {
			item, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			text := strings.TrimSpace(asString(item["text"]))
			start := asFloat(item["start"])
			end := asFloat(item["end"])
			segments = append(segments, config.Segment{
				Start: start,
				End:   end,
				Text:  text,
			})
		}
	} else if raw, ok := data["transcription"].([]any); ok {
		for _, entry := range raw {
			item, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			text := strings.TrimSpace(asString(item["text"]))
			offsets, _ := item["offsets"].(map[string]any)
			startMs := asFloat(offsets["from"])
			endMs := asFloat(offsets["to"])
			if startMs == 0 && endMs == 0 {
				timestamps, _ := item["timestamps"].(map[string]any)
				startMs = parseTimestampMs(asString(timestamps["from"]))
				endMs = parseTimestampMs(asString(timestamps["to"]))
			}
			if endMs <= 0 {
				continue
			}
			segments = append(segments, config.Segment{
				Start: startMs / 1000.0,
				End:   endMs / 1000.0,
				Text:  text,
			})
		}
	}
	text := strings.TrimSpace(strings.Join(extractTexts(segments), " "))
	return segments, text
}

func extractTexts(segments []config.Segment) []string {
	items := make([]string, 0, len(segments))
	for _, seg := range segments {
		if seg.Text != "" {
			items = append(items, seg.Text)
		}
	}
	return items
}

func asString(value any) string {
	if value == nil {
		return ""
	}
	if str, ok := value.(string); ok {
		return str
	}
	return fmt.Sprintf("%v", value)
}

func asFloat(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case float32:
		return float64(v)
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

var timestampRe = regexp.MustCompile(`^(\d{2}):(\d{2}):(\d{2})[,.](\d{3})$`)

func parseTimestampMs(value string) float64 {
	if value == "" {
		return 0
	}
	match := timestampRe.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil {
		return 0
	}
	hours, _ := strconv.Atoi(match[1])
	minutes, _ := strconv.Atoi(match[2])
	seconds, _ := strconv.Atoi(match[3])
	millis, _ := strconv.Atoi(match[4])
	totalSeconds := hours*3600 + minutes*60 + seconds
	return float64(totalSeconds*1000 + millis)
}

func buildPrompt(text string, maxChars int) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || maxChars <= 0 {
		return ""
	}
	if len(trimmed) <= maxChars {
		return trimmed
	}
	return trimmed[len(trimmed)-maxChars:]
}

func filepathJoin(parts ...string) string {
	if len(parts) == 0 {
		return ""
	}
	path := parts[0]
	for _, part := range parts[1:] {
		if part == "" {
			continue
		}
		if strings.HasSuffix(path, "/") {
			path = path + strings.TrimPrefix(part, "/")
		} else {
			path = path + "/" + strings.TrimPrefix(part, "/")
		}
	}
	return path
}
