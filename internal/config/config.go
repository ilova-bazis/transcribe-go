package config

type Config struct {
	InputPath               string
	OutputDir               string
	Model                   string
	ModelPath               string
	Lang                    string
	ChunkSizeSeconds        float64
	Concurrency             int
	ModelDir                string
	WhisperBin              string
	MaxLen                  int
	MaxContext              int
	AudioCtx                int
	VAD                     bool
	VADMaxSpeechDurationSec float64
	NoFlashAttn             bool
	NoGPU                   bool
	SilenceNoiseDB          int
	SilenceMinDuration      float64
	MaxChunkDuration        float64
	OverlapSeconds          float64
	CarryPrompt             bool
	PromptLength            int
}

type Chunk struct {
	Index      int
	Start      float64
	End        float64
	Duration   float64
	Offset     float64
	Path       string
	MergeStart float64
}

type Segment struct {
	Start     float64
	End       float64
	Text      string
	SpeakerID *string
}

type ChunkResult struct {
	Chunk    Chunk
	Segments []Segment
	Text     string
	Language string
}

type Metadata struct {
	TotalDuration    float64
	Model            string
	DetectedLanguage string
}
