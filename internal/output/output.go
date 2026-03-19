package output

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"transcribe-go/internal/config"
	"transcribe-go/internal/utils"
)

const (
	TranscriptTXTName  = "transcript_v1.txt"
	TranscriptJSONName = "transcript_v1.json"
	RunJSONName        = "run_v1.json"
	RawSRTName         = "transcript_v1.srt"
)

type Paths struct {
	TranscriptTXT  string
	TranscriptJSON string
	RunJSON        string
	RawSRT         string
}

type StagedPaths struct {
	TranscriptTXT  string
	TranscriptJSON string
	RunJSON        string
}

type TranscriptPayload struct {
	SchemaVersion    string              `json:"schema_version"`
	Status           string              `json:"status"`
	Task             string              `json:"task"`
	Text             string              `json:"text"`
	NoSpeechDetected bool                `json:"no_speech_detected"`
	Language         TranscriptLanguage  `json:"language"`
	Engine           TranscriptEngine    `json:"engine"`
	Audio            TranscriptAudio     `json:"audio"`
	Segments         []TranscriptSegment `json:"segments"`
	Warnings         []TranscriptWarning `json:"warnings"`
	Timing           TranscriptTiming    `json:"timing"`
}

type TranscriptLanguage struct {
	Requested string `json:"requested,omitempty"`
	Detected  string `json:"detected,omitempty"`
	Used      string `json:"used,omitempty"`
	Mode      string `json:"mode"`
}

type TranscriptEngine struct {
	Name         string `json:"name"`
	Binary       string `json:"binary"`
	Model        string `json:"model"`
	ModelFamily  string `json:"model_family"`
	ModelVariant string `json:"model_variant"`
}

type TranscriptAudio struct {
	SourcePath       string `json:"source_path"`
	NormalizedFormat string `json:"normalized_format"`
	SampleRateHz     int    `json:"sample_rate_hz"`
	Channels         int    `json:"channels"`
	DurationMS       int    `json:"duration_ms"`
}

type TranscriptSegment struct {
	Index   int    `json:"index"`
	StartMS int    `json:"start_ms"`
	EndMS   int    `json:"end_ms"`
	Text    string `json:"text"`
}

type TranscriptWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type TranscriptTiming struct {
	StartedAt   string `json:"started_at"`
	CompletedAt string `json:"completed_at"`
	RuntimeMS   int    `json:"runtime_ms"`
}

type RunPayload struct {
	SchemaVersion     string              `json:"schema_version"`
	Status            string              `json:"status"`
	CLI               RunCLI              `json:"cli"`
	Invocation        map[string]any      `json:"invocation"`
	ResolvedPaths     RunResolvedPaths    `json:"resolved_paths"`
	Normalization     RunNormalization    `json:"normalization"`
	OutputFiles       []string            `json:"output_files"`
	Timing            TranscriptTiming    `json:"timing"`
	Error             *RunError           `json:"error,omitempty"`
	Warnings          []TranscriptWarning `json:"warnings,omitempty"`
	Metadata          map[string]string   `json:"metadata,omitempty"`
	AdditionalContext map[string]any      `json:"additional_context,omitempty"`
}

type RunCLI struct {
	Version string `json:"version"`
	Task    string `json:"task"`
}

type RunResolvedPaths struct {
	InputPath  string `json:"input_path"`
	OutputDir  string `json:"output_dir"`
	WhisperBin string `json:"whisper_bin"`
	FFmpegBin  string `json:"ffmpeg_bin"`
	FFprobeBin string `json:"ffprobe_bin"`
	ModelPath  string `json:"model_path"`
}

type RunNormalization struct {
	Format       string `json:"format"`
	SampleRateHz int    `json:"sample_rate_hz"`
	Channels     int    `json:"channels"`
	Codec        string `json:"codec"`
}

type RunError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func RequiredPaths(outputDir string) Paths {
	return Paths{
		TranscriptTXT:  filepath.Join(outputDir, TranscriptTXTName),
		TranscriptJSON: filepath.Join(outputDir, TranscriptJSONName),
		RunJSON:        filepath.Join(outputDir, RunJSONName),
		RawSRT:         filepath.Join(outputDir, RawSRTName),
	}
}

func RequiredStagedPaths(paths Paths) StagedPaths {
	return StagedPaths{
		TranscriptTXT:  paths.TranscriptTXT + ".tmp",
		TranscriptJSON: paths.TranscriptJSON + ".tmp",
		RunJSON:        paths.RunJSON + ".tmp",
	}
}

func CheckRequiredOutputs(paths Paths, overwrite bool) error {
	if overwrite {
		return nil
	}
	for _, path := range []string{paths.TranscriptTXT, paths.TranscriptJSON, paths.RunJSON} {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("required output already exists: %s", filepath.Base(path))
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func WriteTXT(path string, text string) (string, error) {
	content := strings.TrimSpace(text) + "\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	utils.LogStage("OUTPUT", fmt.Sprintf("Wrote %s", filepath.Base(path)))
	return path, nil
}

func NoSpeechText(text string) string {
	if strings.TrimSpace(text) == "" {
		return "[NO SPEECH DETECTED]"
	}
	return strings.TrimSpace(text)
}

func BuildTranscriptPayload(metadata config.Metadata, segments []config.Segment, text string, requestedLanguage string, languageMode string, whisperBin string, modelPath string, inputPath string, startedAt time.Time, completedAt time.Time) TranscriptPayload {
	usedLanguage := strings.TrimSpace(metadata.DetectedLanguage)
	if usedLanguage == "" {
		usedLanguage = strings.TrimSpace(requestedLanguage)
	}
	noSpeech := strings.TrimSpace(text) == ""
	finalText := strings.TrimSpace(text)
	return TranscriptPayload{
		SchemaVersion:    "1.0",
		Status:           "completed",
		Task:             "transcribe",
		Text:             finalText,
		NoSpeechDetected: noSpeech,
		Language: TranscriptLanguage{
			Requested: strings.TrimSpace(requestedLanguage),
			Detected:  strings.TrimSpace(metadata.DetectedLanguage),
			Used:      usedLanguage,
			Mode:      languageMode,
		},
		Engine: TranscriptEngine{
			Name:         "whisper.cpp",
			Binary:       whisperBin,
			Model:        modelPath,
			ModelFamily:  "whisper",
			ModelVariant: strings.TrimSpace(metadata.Model),
		},
		Audio: TranscriptAudio{
			SourcePath:       inputPath,
			NormalizedFormat: "wav",
			SampleRateHz:     16000,
			Channels:         1,
			DurationMS:       durationMS(metadata.TotalDuration),
		},
		Segments: buildTranscriptSegments(segments),
		Warnings: []TranscriptWarning{},
		Timing: TranscriptTiming{
			StartedAt:   startedAt.UTC().Format(time.RFC3339),
			CompletedAt: completedAt.UTC().Format(time.RFC3339),
			RuntimeMS:   durationBetweenMS(startedAt, completedAt),
		},
	}
}

func WriteTranscriptJSON(path string, payload TranscriptPayload, pretty bool) (string, error) {
	data, err := marshalJSON(payload, pretty)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	utils.LogStage("OUTPUT", fmt.Sprintf("Wrote %s", filepath.Base(path)))
	return path, nil
}

func WriteRunJSON(path string, payload RunPayload, pretty bool) (string, error) {
	data, err := marshalJSON(payload, pretty)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	utils.LogStage("OUTPUT", fmt.Sprintf("Wrote %s", filepath.Base(path)))
	return path, nil
}

func ValidateSuccessOutputs(paths Paths, transcriptPayload TranscriptPayload, runPayload RunPayload) error {
	textData, err := os.ReadFile(paths.TranscriptTXT)
	if err != nil {
		return fmt.Errorf("read transcript text output: %w", err)
	}
	if len(textData) == 0 {
		return errors.New("transcript text output is empty")
	}
	if textData[len(textData)-1] != '\n' {
		return errors.New("transcript text output must end with a trailing newline")
	}
	textValue := strings.TrimSpace(string(textData))
	if transcriptPayload.NoSpeechDetected {
		if string(textData) != "[NO SPEECH DETECTED]\n" {
			return errors.New("no-speech transcript text output is invalid")
		}
	} else {
		if textValue == "" {
			return errors.New("transcript text output must be non-empty")
		}
		if textValue == "[NO SPEECH DETECTED]" {
			return errors.New("speech transcript text output must not contain the no-speech marker")
		}
	}

	if err := validateJSONFile(paths.TranscriptJSON); err != nil {
		return fmt.Errorf("validate transcript json output: %w", err)
	}
	if err := validateJSONFile(paths.RunJSON); err != nil {
		return fmt.Errorf("validate run json output: %w", err)
	}
	if err := validateTranscriptPayload(transcriptPayload); err != nil {
		return fmt.Errorf("validate transcript payload: %w", err)
	}
	if err := validateRunPayload(runPayload); err != nil {
		return fmt.Errorf("validate run payload: %w", err)
	}
	return nil
}

func PromoteStagedOutputs(staged StagedPaths, final Paths) error {
	for _, move := range []struct {
		src string
		dst string
	}{
		{src: staged.TranscriptTXT, dst: final.TranscriptTXT},
		{src: staged.TranscriptJSON, dst: final.TranscriptJSON},
		{src: staged.RunJSON, dst: final.RunJSON},
	} {
		if err := os.Rename(move.src, move.dst); err != nil {
			return err
		}
	}
	return nil
}

func CleanupStagedOutputs(staged StagedPaths) {
	for _, path := range []string{staged.TranscriptTXT, staged.TranscriptJSON, staged.RunJSON} {
		_ = os.Remove(path)
	}
}

func WriteSRT(path string, segments []config.Segment) (string, error) {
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

func marshalJSON(payload any, pretty bool) ([]byte, error) {
	var (
		data []byte
		err  error
	)
	if pretty {
		data, err = json.MarshalIndent(payload, "", "  ")
	} else {
		data, err = json.Marshal(payload)
	}
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func buildTranscriptSegments(segments []config.Segment) []TranscriptSegment {
	payload := make([]TranscriptSegment, 0, len(segments))
	for idx, segment := range segments {
		payload = append(payload, TranscriptSegment{
			Index:   idx,
			StartMS: durationMS(segment.Start),
			EndMS:   durationMS(segment.End),
			Text:    segment.Text,
		})
	}
	return payload
}

func durationMS(seconds float64) int {
	return int(math.Round(seconds * 1000))
}

func durationBetweenMS(startedAt time.Time, completedAt time.Time) int {
	if completedAt.Before(startedAt) {
		return 0
	}
	return int(completedAt.Sub(startedAt).Milliseconds())
}

func validateJSONFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("json output is empty")
	}
	if data[len(data)-1] != '\n' {
		return errors.New("json output must end with a trailing newline")
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return err
	}
	return nil
}

func validateTranscriptPayload(payload TranscriptPayload) error {
	if payload.SchemaVersion == "" {
		return errors.New("schema_version is required")
	}
	if payload.Status != "completed" {
		return errors.New("transcript status must be completed")
	}
	if payload.Task != "transcribe" {
		return errors.New("transcript task must be transcribe")
	}
	if payload.Language.Mode == "" {
		return errors.New("language.mode is required")
	}
	if payload.Language.Used == "" && payload.Language.Detected == "" && payload.Language.Requested == "" {
		return errors.New("at least one language value must be present")
	}
	previousEnd := -1
	for _, segment := range payload.Segments {
		if segment.StartMS < 0 || segment.EndMS < 0 {
			return errors.New("segment timestamps must be non-negative")
		}
		if segment.EndMS < segment.StartMS {
			return errors.New("segment end must not be before start")
		}
		if previousEnd > segment.StartMS {
			return errors.New("segment timestamps must be monotonic")
		}
		previousEnd = segment.EndMS
	}
	if payload.NoSpeechDetected {
		if payload.Text != "" {
			return errors.New("no-speech transcript json text must be empty")
		}
	} else if strings.TrimSpace(payload.Text) == "" {
		return errors.New("transcript json text must be non-empty when speech is present")
	}
	return nil
}

func validateRunPayload(payload RunPayload) error {
	if payload.SchemaVersion == "" {
		return errors.New("run schema_version is required")
	}
	if payload.CLI.Task != "transcribe" {
		return errors.New("run task must be transcribe")
	}
	if payload.Status != "completed" && payload.Status != "failed" {
		return errors.New("run status must be completed or failed")
	}
	if payload.Status == "failed" && payload.Error == nil {
		return errors.New("failed run must include error details")
	}
	return nil
}
