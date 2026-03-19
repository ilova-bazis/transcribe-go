package output

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"transcribe-go/internal/config"
)

func TestValidateSuccessOutputsAcceptsSpeechOutputs(t *testing.T) {
	dir := t.TempDir()
	paths := RequiredPaths(dir)
	payload := TranscriptPayload{
		SchemaVersion: "1.0",
		Status:        "completed",
		Task:          "transcribe",
		Text:          "hello world",
		Language: TranscriptLanguage{
			Requested: "en",
			Used:      "en",
			Mode:      "explicit",
		},
		Segments: []TranscriptSegment{{Index: 0, StartMS: 0, EndMS: 1200, Text: "hello world"}},
	}
	runPayload := RunPayload{
		SchemaVersion: "1.0",
		Status:        "completed",
		CLI:           RunCLI{Task: "transcribe", Version: "dev"},
	}
	writeTestOutputs(t, paths, "hello world\n", payload, runPayload)

	if err := ValidateSuccessOutputs(paths, payload, runPayload); err != nil {
		t.Fatalf("ValidateSuccessOutputs() error = %v, want nil", err)
	}
}

func TestValidateSuccessOutputsAcceptsNoSpeechOutputs(t *testing.T) {
	dir := t.TempDir()
	paths := RequiredPaths(dir)
	payload := TranscriptPayload{
		SchemaVersion:    "1.0",
		Status:           "completed",
		Task:             "transcribe",
		Text:             "",
		NoSpeechDetected: true,
		Language: TranscriptLanguage{
			Mode: "auto",
			Used: "en",
		},
		Segments: []TranscriptSegment{},
	}
	runPayload := RunPayload{
		SchemaVersion: "1.0",
		Status:        "completed",
		CLI:           RunCLI{Task: "transcribe", Version: "dev"},
	}
	writeTestOutputs(t, paths, "[NO SPEECH DETECTED]\n", payload, runPayload)

	if err := ValidateSuccessOutputs(paths, payload, runPayload); err != nil {
		t.Fatalf("ValidateSuccessOutputs() error = %v, want nil", err)
	}
}

func TestValidateSuccessOutputsRejectsNonMonotonicSegments(t *testing.T) {
	dir := t.TempDir()
	paths := RequiredPaths(dir)
	payload := TranscriptPayload{
		SchemaVersion: "1.0",
		Status:        "completed",
		Task:          "transcribe",
		Text:          "hello again",
		Language: TranscriptLanguage{
			Mode: "explicit",
			Used: "en",
		},
		Segments: []TranscriptSegment{
			{Index: 0, StartMS: 1000, EndMS: 2000, Text: "a"},
			{Index: 1, StartMS: 1500, EndMS: 2500, Text: "b"},
		},
	}
	runPayload := RunPayload{
		SchemaVersion: "1.0",
		Status:        "completed",
		CLI:           RunCLI{Task: "transcribe", Version: "dev"},
	}
	writeTestOutputs(t, paths, "hello again\n", payload, runPayload)

	if err := ValidateSuccessOutputs(paths, payload, runPayload); err == nil {
		t.Fatal("expected validation error for non-monotonic segments")
	}
}

func TestBuildTranscriptPayloadMarksNoSpeech(t *testing.T) {
	startedAt := time.Date(2026, 3, 19, 20, 0, 0, 0, time.UTC)
	completedAt := startedAt.Add(2 * time.Second)
	payload := BuildTranscriptPayload(
		config.Metadata{TotalDuration: 1.5, Model: "large-v3", DetectedLanguage: "ru"},
		nil,
		"",
		"",
		"auto",
		"/usr/bin/whisper-cli",
		"/models/ggml-large-v3.bin",
		"/audio/input.wav",
		startedAt,
		completedAt,
	)

	if !payload.NoSpeechDetected {
		t.Fatal("expected NoSpeechDetected to be true")
	}
	if payload.Text != "" {
		t.Fatalf("payload.Text = %q, want empty", payload.Text)
	}
	if payload.Audio.DurationMS != 1500 {
		t.Fatalf("payload.Audio.DurationMS = %d, want 1500", payload.Audio.DurationMS)
	}
	if payload.Language.Detected != "ru" {
		t.Fatalf("payload.Language.Detected = %q, want %q", payload.Language.Detected, "ru")
	}
}

func TestCheckRequiredOutputsRejectsExistingRequiredFile(t *testing.T) {
	dir := t.TempDir()
	paths := RequiredPaths(dir)
	if err := os.WriteFile(paths.TranscriptTXT, []byte("exists\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	if err := CheckRequiredOutputs(paths, false); err == nil {
		t.Fatal("expected existing output rejection")
	}
}

func TestPromoteStagedOutputsMovesFiles(t *testing.T) {
	dir := t.TempDir()
	paths := RequiredPaths(dir)
	staged := RequiredStagedPaths(paths)
	for _, file := range []string{staged.TranscriptTXT, staged.TranscriptJSON, staged.RunJSON} {
		if err := os.WriteFile(file, []byte("x\n"), 0o644); err != nil {
			t.Fatalf("WriteFile(%s) error = %v", file, err)
		}
	}

	if err := PromoteStagedOutputs(staged, paths); err != nil {
		t.Fatalf("PromoteStagedOutputs() error = %v", err)
	}
	for _, file := range []string{paths.TranscriptTXT, paths.TranscriptJSON, paths.RunJSON} {
		if _, err := os.Stat(file); err != nil {
			t.Fatalf("Stat(%s) error = %v", file, err)
		}
	}
}

func writeTestOutputs(t *testing.T, paths Paths, txt string, transcriptPayload TranscriptPayload, runPayload RunPayload) {
	t.Helper()
	if err := os.WriteFile(paths.TranscriptTXT, []byte(txt), 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", filepath.Base(paths.TranscriptTXT), err)
	}
	transcriptData, err := marshalJSON(transcriptPayload, true)
	if err != nil {
		t.Fatalf("marshalJSON(transcript) error = %v", err)
	}
	if err := os.WriteFile(paths.TranscriptJSON, transcriptData, 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", filepath.Base(paths.TranscriptJSON), err)
	}
	runData, err := marshalJSON(runPayload, true)
	if err != nil {
		t.Fatalf("marshalJSON(run) error = %v", err)
	}
	if err := os.WriteFile(paths.RunJSON, runData, 0o644); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", filepath.Base(paths.RunJSON), err)
	}
}
