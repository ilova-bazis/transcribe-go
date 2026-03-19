package output

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"transcribe-go/internal/config"
	"transcribe-go/internal/utils"
)

func WriteTXT(outputDir, baseName, text string) (string, error) {
	path := filepath.Join(outputDir, baseName+".txt")
	content := strings.TrimSpace(text) + "\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	utils.LogStage("OUTPUT", fmt.Sprintf("Wrote %s", filepath.Base(path)))
	return path, nil
}

func WriteJSON(outputDir, baseName string, metadata config.Metadata, segments []config.Segment) (string, error) {
	path := filepath.Join(outputDir, baseName+".json")
	payload := map[string]any{
		"metadata": map[string]any{
			"total_duration":    metadata.TotalDuration,
			"model":             metadata.Model,
			"detected_language": metadata.DetectedLanguage,
		},
		"segments": buildSegmentPayload(segments),
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	utils.LogStage("OUTPUT", fmt.Sprintf("Wrote %s", filepath.Base(path)))
	return path, nil
}

func WriteSRT(outputDir, baseName string, segments []config.Segment) (string, error) {
	path := filepath.Join(outputDir, baseName+".srt")
	var builder strings.Builder
	for idx, segment := range segments {
		builder.WriteString(fmt.Sprintf("%d\n", idx+1))
		start := utils.FormatSRTTimestamp(segment.Start)
		end := utils.FormatSRTTimestamp(segment.End)
		builder.WriteString(fmt.Sprintf("%s --> %s\n", start, end))
		builder.WriteString(strings.TrimSpace(segment.Text))
		builder.WriteString("\n\n")
	}
	if err := os.WriteFile(path, []byte(strings.TrimSpace(builder.String())+"\n"), 0o644); err != nil {
		return "", err
	}
	utils.LogStage("OUTPUT", fmt.Sprintf("Wrote %s", filepath.Base(path)))
	return path, nil
}

func buildSegmentPayload(segments []config.Segment) []map[string]any {
	payload := make([]map[string]any, 0, len(segments))
	for _, segment := range segments {
		payload = append(payload, map[string]any{
			"start":      segment.Start,
			"end":        segment.End,
			"text":       segment.Text,
			"speaker_id": segment.SpeakerID,
		})
	}
	return payload
}
