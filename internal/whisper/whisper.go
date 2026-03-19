package whisper

import (
	"encoding/json"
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
	BaseModelRepo  = "ggerganov/whisper.cpp"
	TajikModelRepo = "re-skill/whisper-large-v3-turbo-tj"
)

var baseModelFiles = map[string]string{
	"tiny":     "ggml-tiny.bin",
	"base":     "ggml-base.bin",
	"small":    "ggml-small.bin",
	"medium":   "ggml-medium.bin",
	"large":    "ggml-large-v3.bin",
	"large-v3": "ggml-large-v3.bin",
}

var tajikCandidates = []string{
	"ggml-whisper-large-tj.bin",
	"ggml-large-v3-turbo-tj.bin",
	"ggml-model.bin",
	"gguf-large-v3-turbo-tj.gguf",
	"gguf-model.gguf",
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
		return explicitPath, nil
	}
	if err := utils.EnsureDir(modelDir); err != nil {
		return "", err
	}
	if NormalizeLanguage(lang) == "tg" {
		return ensureTajikModel(modelDir)
	}
	modelName := NormalizeModelName(model)
	filename, ok := baseModelFiles[modelName]
	if !ok {
		return "", fmt.Errorf("unsupported model: %s", model)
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

func ensureTajikModel(modelDir string) (string, error) {
	for _, candidate := range tajikCandidates {
		path := filepath.Join(modelDir, candidate)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	files, err := listHFFiles(TajikModelRepo)
	if err != nil {
		return "", err
	}
	for _, name := range files {
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".bin") && !strings.HasSuffix(lower, ".gguf") {
			continue
		}
		if !strings.Contains(lower, "ggml") && !strings.Contains(lower, "gguf") {
			continue
		}
		target := filepath.Join(modelDir, name)
		utils.LogStage("MODEL", fmt.Sprintf("Downloading Tajik model %s", name))
		url := fmt.Sprintf("https://huggingface.co/%s/resolve/main/%s", TajikModelRepo, name)
		if err := downloadFile(url, target); err != nil {
			return "", err
		}
		return target, nil
	}
	return "", errors.New("no ggml/gguf artifact found for Tajik model")
}

func listHFFiles(repo string) ([]string, error) {
	url := fmt.Sprintf("https://huggingface.co/api/models/%s", repo)
	resp, err := http.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("unexpected status: %s", resp.Status)
	}
	payload := map[string]any{}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	siblings, ok := payload["siblings"].([]any)
	if !ok {
		return nil, nil
	}
	files := make([]string, 0, len(siblings))
	for _, entry := range siblings {
		item, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if name, ok := item["rfilename"].(string); ok {
			files = append(files, name)
		}
	}
	return files, nil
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
