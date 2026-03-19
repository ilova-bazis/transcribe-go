package whisper

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"transcribe-go/internal/utils"
)

const (
	BaseModelRepo = "ggerganov/whisper.cpp"
)

var baseModelFiles = map[string]string{
	"tiny":     "ggml-tiny.bin",
	"base":     "ggml-base.bin",
	"small":    "ggml-small.bin",
	"medium":   "ggml-medium.bin",
	"large":    "ggml-large-v3.bin",
	"large-v3": "ggml-large-v3.bin",
}

func NormalizeLanguage(lang string) string {
	value := strings.TrimSpace(strings.ToLower(lang))
	if value == "auto" {
		return ""
	}
	return value
}

func NormalizeModelName(model string) string {
	value := strings.TrimSpace(strings.ToLower(model))
	if value == "large" {
		return "large-v3"
	}
	return value
}

func ModelVariant(model string, modelPath string) string {
	name := NormalizeModelName(model)
	if _, ok := baseModelFiles[name]; ok {
		return name
	}
	base := strings.TrimSpace(filepath.Base(modelPath))
	base = strings.TrimSuffix(base, filepath.Ext(base))
	base = strings.TrimPrefix(base, "ggml-")
	base = strings.TrimPrefix(base, "gguf-")
	return base
}

func EnsureWhisperBin() (string, error) {
	path := utils.ResolveWhisperBin()
	if path == "" {
		return "", errors.New("whisper.cpp binary not found in PATH or WHISPER_CPP_BIN")
	}
	return path, nil
}

func DetectGPU() bool {
	_, _, err := utils.RunCommand([]string{"nvidia-smi", "-L"}, nil)
	return err == nil
}

func EnsureModel(model, lang, modelDir, explicitPath string) (string, error) {
	if explicitPath != "" {
		if _, err := os.Stat(explicitPath); err != nil {
			return "", fmt.Errorf("model path not found: %s", explicitPath)
		}
		if err := ValidateModelLanguage(explicitPath, lang, lang == ""); err != nil {
			return "", err
		}
		return explicitPath, nil
	}
	if model != "" {
		if _, err := os.Stat(model); err == nil {
			if err := ValidateModelLanguage(model, lang, lang == ""); err != nil {
				return "", err
			}
			return model, nil
		}
	}
	if err := utils.EnsureDir(modelDir); err != nil {
		return "", err
	}
	modelName := NormalizeModelName(model)
	filename, ok := baseModelFiles[modelName]
	if !ok {
		return "", fmt.Errorf("unsupported model: %s", model)
	}
	if err := ValidateModelLanguage(filename, lang, lang == ""); err != nil {
		return "", err
	}
	target := filepath.Join(modelDir, filename)
	if _, err := os.Stat(target); err == nil {
		return target, nil
	}
	url := fmt.Sprintf("https://huggingface.co/%s/resolve/main/%s", BaseModelRepo, filename)
	utils.LogStage("MODEL", fmt.Sprintf("Downloading %s", filename))
	if err := downloadFile(url, target); err != nil {
		return "", err
	}
	return target, nil
}

func ValidateModelLanguage(model string, lang string, autoMode bool) error {
	if !LooksEnglishOnlyModel(model) {
		return nil
	}
	requested := NormalizeLanguage(lang)
	if requested == "" && !autoMode {
		return nil
	}
	if requested == "en" {
		return nil
	}
	if requested == "" && autoMode {
		return fmt.Errorf("english-only model is incompatible with auto language mode: %s", model)
	}
	return fmt.Errorf("english-only model is incompatible with requested language %q: %s", requested, model)
}

func LooksEnglishOnlyModel(model string) bool {
	lower := strings.ToLower(strings.TrimSpace(filepath.Base(model)))
	return strings.Contains(lower, ".en") || strings.Contains(lower, "-en") || strings.Contains(lower, "_en")
}

func downloadFile(url, destination string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download failed: %s", resp.Status)
	}
	tmp := destination + ".part"
	file, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(file, resp.Body); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, destination)
}

func WhisperCommand(
	whisperBin string,
	modelPath string,
	audioPath string,
	outputPrefix string,
	language string,
	useGPU bool,
	maxLen int,
	maxContext int,
	audioCtx int,
	vad bool,
	vadMaxSpeechDuration float64,
	noFlashAttn bool,
	prompt string,
	carryPrompt bool,
) []string {
	cmd := []string{
		whisperBin,
		"-m",
		modelPath,
		"-f",
		audioPath,
		"-oj",
		"-of",
		outputPrefix,
	}
	if maxLen > 0 {
		cmd = append(cmd, "-ml", fmt.Sprintf("%d", maxLen))
	}
	if maxContext > 0 {
		cmd = append(cmd, "-mc", fmt.Sprintf("%d", maxContext))
	}
	if audioCtx > 0 {
		cmd = append(cmd, "-ac", fmt.Sprintf("%d", audioCtx))
	}
	if vad {
		cmd = append(cmd, "--vad")
		if vadMaxSpeechDuration > 0 {
			cmd = append(cmd, "-vmsd", fmt.Sprintf("%.2f", vadMaxSpeechDuration))
		}
	}
	if language != "" {
		cmd = append(cmd, "-l", language)
	}
	if prompt != "" {
		cmd = append(cmd, "--prompt", prompt)
		if carryPrompt {
			cmd = append(cmd, "--carry-initial-prompt")
		}
	}
	if noFlashAttn {
		cmd = append(cmd, "-nfa")
	}
	if !useGPU {
		cmd = append(cmd, "-ng")
	}
	return cmd
}
