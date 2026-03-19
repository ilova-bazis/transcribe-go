package apperr

import (
	"context"
	"errors"
	"testing"
)

func TestExitCodeReturnsWrappedCode(t *testing.T) {
	err := Wrap(CodeModelFailure, errors.New("boom"), "resolve model")
	if got := ExitCode(err); got != int(CodeModelFailure) {
		t.Fatalf("ExitCode() = %d, want %d", got, CodeModelFailure)
	}
}

func TestExitCodeReturnsTimeoutForDeadlineExceeded(t *testing.T) {
	err := Wrap(CodeWhisperFailure, context.DeadlineExceeded, "transcribe")
	if got := ExitCode(err); got != int(CodeTimeout) {
		t.Fatalf("ExitCode() = %d, want %d", got, CodeTimeout)
	}
}

func TestExitCodeDefaultsToInternal(t *testing.T) {
	if got := ExitCode(errors.New("plain error")); got != int(CodeInternal) {
		t.Fatalf("ExitCode() = %d, want %d", got, CodeInternal)
	}
}
