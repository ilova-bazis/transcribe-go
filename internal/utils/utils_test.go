package utils

import "testing"

func TestParseDurationSupportsShortForms(t *testing.T) {
	tests := []struct {
		input string
		want  float64
	}{
		{input: "90", want: 90},
		{input: "2m", want: 120},
		{input: "1.5h", want: 5400},
		{input: "01:30", want: 90},
		{input: "01:02:03", want: 3723},
	}

	for _, tt := range tests {
		got, err := ParseDuration(tt.input)
		if err != nil {
			t.Fatalf("ParseDuration(%q) error = %v", tt.input, err)
		}
		if got != tt.want {
			t.Fatalf("ParseDuration(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

func TestParseDurationRejectsInvalidInput(t *testing.T) {
	if _, err := ParseDuration("nope"); err == nil {
		t.Fatal("expected ParseDuration error")
	}
}

func TestFormatSRTTimestampFormatsExpectedValue(t *testing.T) {
	if got := FormatSRTTimestamp(3661.275); got != "01:01:01,275" {
		t.Fatalf("FormatSRTTimestamp() = %q, want %q", got, "01:01:01,275")
	}
}

func TestFormatSRTTimestampClampsNegativeValues(t *testing.T) {
	if got := FormatSRTTimestamp(-3.2); got != "00:00:00,000" {
		t.Fatalf("FormatSRTTimestamp() = %q, want %q", got, "00:00:00,000")
	}
}
