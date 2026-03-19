package splitter

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"transcribe-go/internal/config"
	"transcribe-go/internal/utils"
)

var (
	silenceStartRe = regexp.MustCompile(`silence_start:\s*(\d+(?:\.\d+)?)`)
	silenceEndRe   = regexp.MustCompile(`silence_end:\s*(\d+(?:\.\d+)?)`)
)

func GetMediaDuration(inputPath string) (float64, error) {
	stdout, stderr, err := utils.RunCommand([]string{
		"ffprobe",
		"-v",
		"error",
		"-show_entries",
		"format=duration",
		"-of",
		"default=noprint_wrappers=1:nokey=1",
		inputPath,
	}, nil)
	if err != nil {
		return 0, &utils.CommandError{
			Message: "Failed to read media duration",
			Command: []string{"ffprobe", inputPath},
			Stderr:  stderr,
			Stdout:  stdout,
		}
	}
	value := strings.TrimSpace(stdout)
	duration, parseErr := strconv.ParseFloat(value, 64)
	if parseErr != nil {
		return 0, fmt.Errorf("invalid duration output: %s", value)
	}
	return duration, nil
}

func DetectSilences(inputPath string, noiseDB int, minDuration float64) ([][2]float64, error) {
	cmd := []string{
		"ffmpeg",
		"-i",
		inputPath,
		"-af",
		fmt.Sprintf("silencedetect=noise=%ddB:d=%.2f", noiseDB, minDuration),
		"-f",
		"null",
		"-",
	}
	utils.LogStage("SPLIT", "Running silence detection")
	_, stderr, err := utils.RunCommand(cmd, nil)
	if err != nil {
		return nil, &utils.CommandError{
			Message: "Silence detection failed",
			Command: cmd,
			Stderr:  stderr,
		}
	}

	var silences [][2]float64
	var currentStart *float64
	for _, line := range strings.Split(stderr, "\n") {
		if match := silenceStartRe.FindStringSubmatch(line); match != nil {
			value, parseErr := strconv.ParseFloat(match[1], 64)
			if parseErr == nil {
				currentStart = &value
			}
			continue
		}
		if match := silenceEndRe.FindStringSubmatch(line); match != nil {
			endValue, parseErr := strconv.ParseFloat(match[1], 64)
			if parseErr != nil {
				continue
			}
			startValue := endValue
			if currentStart != nil {
				startValue = *currentStart
			}
			silences = append(silences, [2]float64{startValue, endValue})
			currentStart = nil
		}
	}
	return silences, nil
}

func pickCutTime(silences [][2]float64, currentStart, targetEnd float64, latestEnd *float64) *float64 {
	var bestDiff *float64
	var bestTime *float64
	for _, silence := range silences {
		silenceStart := silence[0]
		silenceEnd := silence[1]
		if silenceEnd <= currentStart {
			continue
		}
		if latestEnd != nil && silenceStart > *latestEnd {
			continue
		}
		candidate := targetEnd
		if candidate < silenceStart {
			candidate = silenceStart
		}
		if candidate > silenceEnd {
			candidate = silenceEnd
		}
		if latestEnd != nil && candidate > *latestEnd {
			candidate = *latestEnd
		}
		if candidate <= currentStart {
			continue
		}
		diff := targetEnd - candidate
		if diff < 0 {
			diff = -diff
		}
		if bestDiff == nil || diff < *bestDiff {
			bestDiff = &diff
			bestTime = &candidate
		}
	}
	return bestTime
}

func planChunks(totalDuration float64, silences [][2]float64, chunkSize float64, maxDuration *float64, overlapSeconds float64) ([][2]float64, error) {
	var chunks [][2]float64
	current := 0.0
	firstChunk := true
	for current < totalDuration {
		targetEnd := current + chunkSize
		var maxLen *float64
		if maxDuration != nil {
			adjusted := *maxDuration
			if !firstChunk && overlapSeconds > 0 {
				adjusted -= overlapSeconds
			}
			maxLen = &adjusted
		}
		var latestEnd *float64
		if maxLen != nil {
			latest := current + *maxLen
			latestEnd = &latest
			if targetEnd > latest {
				targetEnd = latest
			}
		}
		if targetEnd >= totalDuration {
			chunks = append(chunks, [2]float64{current, totalDuration})
			break
		}
		cut := pickCutTime(silences, current, targetEnd, latestEnd)
		if cut == nil {
			if latestEnd != nil {
				cut = latestEnd
			} else {
				return nil, fmt.Errorf("no silence window available to split audio")
			}
		}
		chunks = append(chunks, [2]float64{current, *cut})
		current = *cut
		firstChunk = false
	}
	return chunks, nil
}

func ExtractChunks(inputPath, outputDir string, chunkSize float64, noiseDB int, minDuration float64, maxDuration *float64, overlapSeconds float64) ([]config.Chunk, error) {
	totalDuration, err := GetMediaDuration(inputPath)
	if err != nil {
		return nil, err
	}
	silences, err := DetectSilences(inputPath, noiseDB, minDuration)
	if err != nil {
		return nil, err
	}
	utils.LogStage("SPLIT", fmt.Sprintf("Found %d silence windows", len(silences)))
	planned, err := planChunks(totalDuration, silences, chunkSize, maxDuration, overlapSeconds)
	if err != nil {
		return nil, err
	}

	chunkDir := filepathJoin(outputDir, "chunks")
	if err := utils.EnsureDir(chunkDir); err != nil {
		return nil, err
	}

	chunks := make([]config.Chunk, 0, len(planned))
	for idx, window := range planned {
		baseStart := window[0]
		baseEnd := window[1]
		start := baseStart
		if overlapSeconds > 0 && idx > 0 {
			start = baseStart - overlapSeconds
			if start < 0 {
				start = 0
			}
		}
		duration := baseEnd - start
		outputPath := filepathJoin(chunkDir, fmt.Sprintf("chunk_%04d.wav", idx+1))
		cmd := []string{
			"ffmpeg",
			"-y",
			"-i",
			inputPath,
			"-ss",
			fmt.Sprintf("%.3f", start),
			"-t",
			fmt.Sprintf("%.3f", duration),
			"-ar",
			"16000",
			"-ac",
			"1",
			"-c:a",
			"pcm_s16le",
			outputPath,
		}
		utils.LogStage("SPLIT", fmt.Sprintf("Extracting chunk %d (%.2fs → %.2fs)", idx+1, start, baseEnd))
		if _, stderr, err := utils.RunCommand(cmd, nil); err != nil {
			return nil, &utils.CommandError{
				Message: "Chunk extraction failed",
				Command: cmd,
				Stderr:  stderr,
			}
		}
		chunks = append(chunks, config.Chunk{
			Index:      idx + 1,
			Start:      start,
			End:        baseEnd,
			Duration:   duration,
			Offset:     start,
			Path:       outputPath,
			MergeStart: baseStart,
		})
	}
	utils.LogStage("SPLIT", fmt.Sprintf("Prepared %d chunks", len(chunks)))
	return chunks, nil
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
