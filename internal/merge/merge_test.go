package merge

import (
	"testing"

	"transcribe-go/internal/config"
)

func TestMergeResultsDedupesOverlapText(t *testing.T) {
	results := []config.ChunkResult{
		{
			Chunk: config.Chunk{Index: 1, Start: 0, MergeStart: 0},
			Segments: []config.Segment{
				{Start: 0, End: 1, Text: "hello world"},
			},
			Text:     "hello world",
			Language: "en",
		},
		{
			Chunk: config.Chunk{Index: 2, Start: 4, MergeStart: 5},
			Segments: []config.Segment{
				{Start: 0.2, End: 1.1, Text: "world again"},
			},
			Text:     "world again",
			Language: "en",
		},
	}

	metadata, segments, text := MergeResults(results, 10, "large-v3", "en")

	if metadata.Model != "large-v3" {
		t.Fatalf("metadata.Model = %q, want %q", metadata.Model, "large-v3")
	}
	if len(segments) != 2 {
		t.Fatalf("len(segments) = %d, want %d", len(segments), 2)
	}
	if text != "hello world\nagain" {
		t.Fatalf("text = %q, want %q", text, "hello world\nagain")
	}
}

func TestMergeResultsSkipsDuplicateOverlapSegment(t *testing.T) {
	results := []config.ChunkResult{
		{
			Chunk: config.Chunk{Index: 1, Start: 0, MergeStart: 0},
			Segments: []config.Segment{
				{Start: 0, End: 1, Text: "hello world"},
			},
			Text:     "hello world",
			Language: "en",
		},
		{
			Chunk: config.Chunk{Index: 2, Start: 4, MergeStart: 5},
			Segments: []config.Segment{
				{Start: 0.1, End: 0.8, Text: "hello world"},
				{Start: 1.0, End: 2.0, Text: "new words"},
			},
			Text:     "hello world new words",
			Language: "en",
		},
	}

	_, segments, _ := MergeResults(results, 10, "large-v3", "en")

	if len(segments) != 2 {
		t.Fatalf("len(segments) = %d, want %d", len(segments), 2)
	}
	if segments[1].Text != "new words" {
		t.Fatalf("segments[1].Text = %q, want %q", segments[1].Text, "new words")
	}
}
