package apperr

import (
	"context"
	"errors"
	"fmt"
)

type Code int

const (
	CodeInternal          Code = 1
	CodeInvalidArguments  Code = 2
	CodeInputMissing      Code = 3
	CodeOutputNotWritable Code = 4
	CodeFFmpegFailure     Code = 5
	CodeWhisperFailure    Code = 6
	CodeModelFailure      Code = 7
	CodeTranscription     Code = 8
	CodeOutputValidation  Code = 9
	CodeTimeout           Code = 10
)

type Error struct {
	Code Code
	Err  error
}

func (e *Error) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func New(code Code, message string) error {
	return &Error{
		Code: code,
		Err:  errors.New(message),
	}
}

func Wrap(code Code, err error, format string, args ...any) error {
	if err == nil {
		return nil
	}
	message := fmt.Sprintf(format, args...)
	if message == "" {
		return &Error{Code: code, Err: err}
	}
	return &Error{
		Code: code,
		Err:  fmt.Errorf("%s: %w", message, err),
	}
}

func ExitCode(err error) int {
	if errors.Is(err, context.DeadlineExceeded) {
		return int(CodeTimeout)
	}
	var appError *Error
	if errors.As(err, &appError) {
		return int(appError.Code)
	}
	return int(CodeInternal)
}
