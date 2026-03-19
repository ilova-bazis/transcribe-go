package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"transcribe-go/internal/apperr"
	"transcribe-go/internal/config"
	"transcribe-go/internal/output"
	"transcribe-go/internal/utils"
)

func TestParseConfigAcceptsSpecFlags(t *testing.T) {
	inputPath, outputDir, modelDir, whisperBin, ffmpegBin := setupCLIPaths(t)
	t.Setenv("TRANSCRIBE_MODEL_DIR", modelDir)

	cfg, err := parseConfig([]string{
		"--input", inputPath,
		"--output-dir", outputDir,
		"--model", "large-v3",
		"--whisper-bin", whisperBin,
		"--ffmpeg-bin", ffmpegBin,
		"--language", "ru",
		"--threads", "2",
		"--log-format", "json",
		"--verbose",
	})
	if err != nil {
		t.Fatalf("parseConfig() error = %v", err)
	}
	if cfg.LanguageMode != defaultLanguageModeExplicit {
		t.Fatalf("cfg.LanguageMode = %q, want %q", cfg.LanguageMode, defaultLanguageModeExplicit)
	}
	if cfg.Lang != "ru" {
		t.Fatalf("cfg.Lang = %q, want %q", cfg.Lang, "ru")
	}
	if cfg.Concurrency != 2 {
		t.Fatalf("cfg.Concurrency = %d, want %d", cfg.Concurrency, 2)
	}
	if cfg.LogFormat != defaultLogFormatJSON {
		t.Fatalf("cfg.LogFormat = %q, want %q", cfg.LogFormat, defaultLogFormatJSON)
	}
	if !cfg.Verbose {
		t.Fatal("cfg.Verbose = false, want true")
	}
	if cfg.WhisperBin != whisperBin {
		t.Fatalf("cfg.WhisperBin = %q, want %q", cfg.WhisperBin, whisperBin)
	}
	if cfg.FFmpegBin != ffmpegBin {
		t.Fatalf("cfg.FFmpegBin = %q, want %q", cfg.FFmpegBin, ffmpegBin)
	}
}

func TestParseConfigRejectsExplicitModeWithoutLanguage(t *testing.T) {
	inputPath, outputDir, modelDir, whisperBin, ffmpegBin := setupCLIPaths(t)
	t.Setenv("TRANSCRIBE_MODEL_DIR", modelDir)

	_, err := parseConfig([]string{
		"--input", inputPath,
		"--output-dir", outputDir,
		"--model", "large-v3",
		"--whisper-bin", whisperBin,
		"--ffmpeg-bin", ffmpegBin,
		"--language-mode", "explicit",
	})
	if err == nil {
		t.Fatal("expected parseConfig error")
	}
	if got := apperr.ExitCode(err); got != int(apperr.CodeInvalidArguments) {
		t.Fatalf("ExitCode(err) = %d, want %d", got, apperr.CodeInvalidArguments)
	}
}

func TestParseConfigRejectsUnsupportedAllowedLanguage(t *testing.T) {
	inputPath, outputDir, modelDir, whisperBin, ffmpegBin := setupCLIPaths(t)
	t.Setenv("TRANSCRIBE_MODEL_DIR", modelDir)

	_, err := parseConfig([]string{
		"--input", inputPath,
		"--output-dir", outputDir,
		"--model", "large-v3",
		"--whisper-bin", whisperBin,
		"--ffmpeg-bin", ffmpegBin,
		"--allowed-languages", "en,de",
	})
	if err == nil {
		t.Fatal("expected parseConfig error")
	}
	if got := apperr.ExitCode(err); got != int(apperr.CodeInvalidArguments) {
		t.Fatalf("ExitCode(err) = %d, want %d", got, apperr.CodeInvalidArguments)
	}
}

func TestWriteRunMetadataWritesFailurePayload(t *testing.T) {
	_, outputDir, _, _, _ := setupCLIPaths(t)
	paths := output.RequiredPaths(outputDir)
	cfg := testConfig(outputDir)
	startedAt := time.Date(2026, 3, 19, 20, 0, 0, 0, time.UTC)
	completedAt := startedAt.Add(3 * time.Second)
	runErr := apperr.New(apperr.CodeWhisperFailure, "transcribe chunks failed")

	if err := writeRunMetadata(cfg, paths, startedAt, completedAt, runErr); err != nil {
		t.Fatalf("writeRunMetadata() error = %v", err)
	}

	payload, err := utils.ReadJSON(paths.RunJSON)
	if err != nil {
		t.Fatalf("ReadJSON() error = %v", err)
	}
	if payload["status"] != "failed" {
		t.Fatalf("status = %v, want %q", payload["status"], "failed")
	}
	errorPayload, ok := payload["error"].(map[string]any)
	if !ok {
		t.Fatal("expected error object in run_v1.json")
	}
	if int(errorPayload["code"].(float64)) != int(apperr.CodeWhisperFailure) {
		t.Fatalf("error.code = %v, want %d", errorPayload["code"], apperr.CodeWhisperFailure)
	}
}

func setupCLIPaths(t *testing.T) (string, string, string, string, string) {
	t.Helper()
	root := t.TempDir()
	inputPath := filepath.Join(root, "input.wav")
	outputDir := filepath.Join(root, "out")
	binDir := filepath.Join(root, "bin")
	modelDir := filepath.Join(root, "models")
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(outputDir) error = %v", err)
	}
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(binDir) error = %v", err)
	}
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		t.Fatalf("MkdirAll(modelDir) error = %v", err)
	}
	if err := os.WriteFile(inputPath, []byte("audio"), 0o644); err != nil {
		t.Fatalf("WriteFile(input) error = %v", err)
	}
	whisperBin := writeExecutable(t, filepath.Join(binDir, "whisper-cli"))
	ffmpegBin := writeExecutable(t, filepath.Join(binDir, "ffmpeg"))
	_ = writeExecutable(t, filepath.Join(binDir, "ffprobe"))
	return inputPath, outputDir, modelDir, whisperBin, ffmpegBin
}

func writeExecutable(t *testing.T, path string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatalf("WriteFile(%s) error = %v", path, err)
	}
	return path
}

func testConfig(outputDir string) config.Config {
	return config.Config{
		InputPath:      "/tmp/input.wav",
		OutputDir:      outputDir,
		Model:          "large-v3",
		WhisperBin:     "/usr/bin/whisper-cli",
		FFmpegBin:      "/usr/bin/ffmpeg",
		FFProbeBin:     "/usr/bin/ffprobe",
		LanguageMode:   "auto",
		Concurrency:    1,
		JSONPretty:     true,
		LogFormat:      "text",
		TimeoutSeconds: 0,
	}
}
