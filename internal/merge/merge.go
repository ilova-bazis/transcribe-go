package merge

import (
	"regexp"
	"strings"

	"transcribe-go/internal/config"
)

func MergeResults(results []config.ChunkResult, totalDuration float64, modelName string, detectedLanguage string) (config.Metadata, []config.Segment, string) {
	ordered := make([]config.ChunkResult, len(results))
	copy(ordered, results)
	sortChunks(ordered)

	mergedSegments := make([]config.Segment, 0)
	mergedText := ""
	prevTail := []string{}

	for _, result := range ordered {
		offset := result.Chunk.Start
		mergeStart := result.Chunk.MergeStart
		overlapWindow := mergeStart - result.Chunk.Start
		for _, segment := range result.Segments {
			absStart := segment.Start + offset
			absEnd := segment.End + offset
			if absEnd <= mergeStart {
				continue
			}
			if absStart < mergeStart {
				absStart = mergeStart
			}
			if overlapWindow > 0 && absStart <= mergeStart+overlapWindow {
				if isDuplicateSegment(prevTail, segment.Text) {
					continue
				}
			}
			mergedSegments = append(mergedSegments, config.Segment{
				Start:     absStart,
				End:       absEnd,
				Text:      segment.Text,
				SpeakerID: segment.SpeakerID,
			})
		}

		if strings.TrimSpace(result.Text) != "" {
			if mergedText != "" && mergeStart > result.Chunk.Start {
				mergedText = mergeTextDedupe(mergedText, result.Text)
			} else if mergedText != "" {
				mergedText = strings.TrimSpace(mergedText) + "\n" + strings.TrimSpace(result.Text)
			} else {
				mergedText = result.Text
			}
			prevTail = tailTokens(result.Text, 30)
		}
	}

	metadata := config.Metadata{
		TotalDuration:    totalDuration,
		Model:            modelName,
		DetectedLanguage: detectedLanguage,
	}
	return metadata, mergedSegments, strings.TrimSpace(mergedText)
}

func sortChunks(results []config.ChunkResult) {
	for i := 0; i < len(results)-1; i++ {
		for j := i + 1; j < len(results); j++ {
			if results[j].Chunk.Index < results[i].Chunk.Index {
				results[i], results[j] = results[j], results[i]
			}
		}
	}
}

var tokenRe = regexp.MustCompile(`\s+`)
var trimRe = regexp.MustCompile(`^\W+|\W+$`)

func normalizeToken(token string) string {
	return trimRe.ReplaceAllString(strings.ToLower(token), "")
}

func tailTokens(text string, maxTokens int) []string {
	tokens := tokenRe.Split(strings.TrimSpace(text), -1)
	cleaned := make([]string, 0, len(tokens))
	for _, token := range tokens {
		norm := normalizeToken(token)
		if norm != "" {
			cleaned = append(cleaned, norm)
		}
	}
	if len(cleaned) <= maxTokens {
		return cleaned
	}
	return cleaned[len(cleaned)-maxTokens:]
}

func isDuplicateSegment(prevTail []string, text string) bool {
	if len(prevTail) == 0 {
		return false
	}
	tokens := tokenRe.Split(strings.TrimSpace(text), -1)
	segmentTokens := make([]string, 0, len(tokens))
	for _, token := range tokens {
		norm := normalizeToken(token)
		if norm != "" {
			segmentTokens = append(segmentTokens, norm)
		}
	}
	if len(segmentTokens) == 0 || len(segmentTokens) > len(prevTail) {
		return false
	}
	start := len(prevTail) - len(segmentTokens)
	for i := 0; i < len(segmentTokens); i++ {
		if prevTail[start+i] != segmentTokens[i] {
			return false
		}
	}
	return true
}

func mergeTextDedupe(previous string, current string) string {
	prevTokens := tokenRe.Split(strings.TrimSpace(previous), -1)
	currTokens := tokenRe.Split(strings.TrimSpace(current), -1)
	prevNorm := make([]string, 0, len(prevTokens))
	for _, token := range prevTokens {
		norm := normalizeToken(token)
		if norm != "" {
			prevNorm = append(prevNorm, norm)
		}
	}
	currNorm := make([]string, 0, len(currTokens))
	for _, token := range currTokens {
		norm := normalizeToken(token)
		if norm != "" {
			currNorm = append(currNorm, norm)
		}
	}
	maxCheck := min(len(prevNorm), len(currNorm), 30)
	overlap := 0
	for size := maxCheck; size > 0; size-- {
		match := true
		for i := 0; i < size; i++ {
			if prevNorm[len(prevNorm)-size+i] != currNorm[i] {
				match = false
				break
			}
		}
		if match {
			overlap = size
			break
		}
	}
	if overlap > 0 {
		currTokens = currTokens[overlap:]
	}
	if len(currTokens) == 0 {
		return strings.TrimSpace(previous)
	}
	merged := strings.TrimSpace(strings.Join(currTokens, " "))
	if merged == "" {
		return strings.TrimSpace(previous)
	}
	return strings.TrimSpace(previous) + "\n" + merged
}

func min(values ...int) int {
	if len(values) == 0 {
		return 0
	}
	minVal := values[0]
	for _, val := range values[1:] {
		if val < minVal {
			minVal = val
		}
	}
	return minVal
}
