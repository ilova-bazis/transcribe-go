package utils

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type CommandError struct {
	Message string
	Command []string
	Stdout  string
	Stderr  string
	Cause   error
}

func (e *CommandError) Error() string {
	parts := []string{e.Message}
	if len(e.Command) > 0 {
		parts = append(parts, fmt.Sprintf("Command: %s", strings.Join(e.Command, " ")))
	}
	if strings.TrimSpace(e.Stderr) != "" {
		parts = append(parts, strings.TrimSpace(e.Stderr))
	}
	return strings.Join(parts, "\n")
}

func (e *CommandError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

var (
	logFormat       = "text"
	verboseLogging  bool
	commandDeadline time.Time
)

func ConfigureLogging(format string, verbose bool) {
	value := strings.TrimSpace(strings.ToLower(format))
	if value == "" {
		value = "text"
	}
	logFormat = value
	verboseLogging = verbose
}

func SetCommandTimeout(timeout time.Duration) {
	if timeout <= 0 {
		commandDeadline = time.Time{}
		return
	}
	commandDeadline = time.Now().Add(timeout)
}

func LogStage(stage, message string) {
	if logFormat == "json" {
		payload := map[string]any{
			"ts":      time.Now().UTC().Format(time.RFC3339),
			"stage":   stage,
			"message": message,
		}
		data, err := json.Marshal(payload)
		if err == nil {
			log.Print(string(data))
			return
		}
	}
	log.Printf("%s: %s", stage, message)
}

func LogVerbose(stage, message string) {
	if verboseLogging {
		LogStage(stage, message)
	}
}

func EnsureDir(path string) error {
	return os.MkdirAll(path, 0o755)
}

func DefaultCacheDir() (string, error) {
	if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
		return filepath.Join(xdg, "transcribe", "models"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", "transcribe", "models"), nil
}

func ResolveWhisperBin() string {
	if env := os.Getenv("WHISPER_CPP_BIN"); env != "" {
		return env
	}
	candidates := []string{"whisper.cpp", "whisper", "whisper-cli", "whisper-cli-cuda", "main"}
	for _, name := range candidates {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func RunCommand(cmd []string, env map[string]string) (string, string, error) {
	if len(cmd) == 0 {
		return "", "", errors.New("empty command")
	}
	ctx := context.Background()
	var cancel context.CancelFunc
	if !commandDeadline.IsZero() {
		if time.Now().After(commandDeadline) {
			return "", "", &CommandError{
				Message: "Command timed out",
				Command: cmd,
				Cause:   context.DeadlineExceeded,
			}
		}
		ctx, cancel = context.WithDeadline(ctx, commandDeadline)
		defer cancel()
	}
	command := exec.CommandContext(ctx, cmd[0], cmd[1:]...)
	if env != nil {
		merged := os.Environ()
		for key, value := range env {
			merged = append(merged, fmt.Sprintf("%s=%s", key, value))
		}
		command.Env = merged
	}
	var stdoutBuf bytes.Buffer
	var stderrBuf bytes.Buffer
	command.Stdout = &stdoutBuf
	command.Stderr = &stderrBuf
	LogVerbose("CMD", strings.Join(cmd, " "))
	err := command.Run()
	stdout := stdoutBuf.String()
	stderr := stderrBuf.String()
	if err != nil {
		message := "Command failed"
		if errors.Is(err, context.DeadlineExceeded) {
			message = "Command timed out"
		}
		return stdout, stderr, &CommandError{
			Message: message,
			Command: cmd,
			Stdout:  stdout,
			Stderr:  stderr,
			Cause:   err,
		}
	}
	return stdout, stderr, nil
}

func ParseDuration(input string) (float64, error) {
	value := strings.TrimSpace(strings.ToLower(input))
	if value == "" {
		return 0, errors.New("empty duration")
	}
	if strings.Contains(value, ":") {
		parts := strings.Split(value, ":")
		if len(parts) != 2 && len(parts) != 3 {
			return 0, fmt.Errorf("invalid duration: %s", input)
		}
		nums := make([]float64, len(parts))
		for i, part := range parts {
			parsed, err := strconv.ParseFloat(part, 64)
			if err != nil {
				return 0, fmt.Errorf("invalid duration: %s", input)
			}
			nums[i] = parsed
		}
		if len(nums) == 2 {
			return nums[0]*60 + nums[1], nil
		}
		return nums[0]*3600 + nums[1]*60 + nums[2], nil
	}
	re := regexp.MustCompile(`^(\d+(?:\.\d+)?)([smh]?)$`)
	match := re.FindStringSubmatch(value)
	if match == nil {
		return 0, fmt.Errorf("invalid duration: %s", input)
	}
	num, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return 0, fmt.Errorf("invalid duration: %s", input)
	}
	switch match[2] {
	case "h":
		return num * 3600, nil
	case "m":
		return num * 60, nil
	default:
		return num, nil
	}
}

func FormatSRTTimestamp(seconds float64) string {
	if seconds < 0 {
		seconds = 0
	}
	hours := int(seconds / 3600)
	minutes := int((seconds - float64(hours*3600)) / 60)
	secs := seconds - float64(hours*3600+minutes*60)
	whole := int(secs)
	millis := int((secs - float64(whole)) * 1000)
	if millis == 1000 {
		whole++
		millis = 0
	}
	return fmt.Sprintf("%02d:%02d:%02d,%03d", hours, minutes, whole, millis)
}

func ReadJSON(path string) (map[string]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(data) {
		return nil, errors.New("JSON output is not valid UTF-8")
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	return payload, nil
}
