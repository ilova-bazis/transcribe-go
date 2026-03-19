package splitter

import (
	"fmt"
	"os"
	"path/filepath"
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

func GetMediaDuration(inputPath string, ffprobeBin string) (float64, error) {
	if strings.TrimSpace(ffprobeBin) == "" {
		ffprobeBin = "ffprobe"
	}
	stdout, stderr, err := utils.RunCommand([]string{
		ffprobeBin,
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
			Command: []string{ffprobeBin, inputPath},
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

func NormalizeAudio(inputPath string, workDir string, ffmpegBin string) (string, error) {
	if strings.TrimSpace(ffmpegBin) == "" {
		ffmpegBin = "ffmpeg"
	}
	if err := utils.EnsureDir(workDir); err != nil {
		return "", err
	}
	normalizedPath := filepath.Join(workDir, "normalized.wav")
	cmd := []string{
		ffmpegBin,
		"-y",
		"-i",
		inputPath,
		"-ar",
		"16000",
		"-ac",
		"1",
		"-c:a",
		"pcm_s16le",
		normalizedPath,
	}
	utils.LogStage("NORMALIZE", "Preparing normalized audio")
	if _, stderr, err := utils.RunCommand(cmd, nil); err != nil {
		return "", &utils.CommandError{
			Message: "Audio normalization failed",
			Command: cmd,
			Stderr:  stderr,
		}
	}
	return normalizedPath, nil
}

func DetectSilences(inputPath string, noiseDB int, minDuration float64, ffmpegBin string) ([][2]float64, error) {
	if strings.TrimSpace(ffmpegBin) == "" {
		ffmpegBin = "ffmpeg"
	}
	cmd := []string{
		ffmpegBin,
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
				cutValue := targetEnd
				cut = &cutValue
			}
		}
		chunks = append(chunks, [2]float64{current, *cut})
		current = *cut
		firstChunk = false
	}
	return chunks, nil
}

func ExtractChunks(inputPath string, workDir string, chunkSize float64, noiseDB int, minDuration float64, maxDuration *float64, overlapSeconds float64, ffmpegBin string, ffprobeBin string) ([]config.Chunk, error) {
	if strings.TrimSpace(ffmpegBin) == "" {
		ffmpegBin = "ffmpeg"
	}
	totalDuration, err := GetMediaDuration(inputPath, ffprobeBin)
	if err != nil {
		return nil, err
	}
	silences, err := DetectSilences(inputPath, noiseDB, minDuration, ffmpegBin)
	if err != nil {
		return nil, err
	}
	utils.LogStage("SPLIT", fmt.Sprintf("Found %d silence windows", len(silences)))
	planned, err := planChunks(totalDuration, silences, chunkSize, maxDuration, overlapSeconds)
	if err != nil {
		return nil, err
	}

	chunkDir := filepath.Join(workDir, "chunks")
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
		outputPath := filepath.Join(chunkDir, fmt.Sprintf("chunk_%04d.wav", idx+1))
		cmd := []string{
			ffmpegBin,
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
		utils.LogStage("SPLIT", fmt.Sprintf("Extracting chunk %d (%.2fs -> %.2fs)", idx+1, start, baseEnd))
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

func CleanupWorkDir(workDir string, keep bool) error {
	if keep || strings.TrimSpace(workDir) == "" {
		return nil
	}
	if _, err := os.Stat(workDir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return os.RemoveAll(workDir)
}
