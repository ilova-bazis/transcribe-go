package config

type Config struct {
	InputPath               string
	OutputDir               string
	Model                   string
	WhisperBin              string
	FFmpegBin               string
	FFProbeBin              string
	Lang                    string
	LanguageMode            string
	AllowedLanguages        []string
	BeamSize                int
	Temperature             float64
	VADModel                string
	KeepTemp                bool
	Overwrite               bool
	JSONPretty              bool
	TimeoutSeconds          int
	LogFormat               string
	Verbose                 bool
	JobID                   string
	ObjectID                string
	SourceID                string
	ChunkSizeSeconds        float64
	Concurrency             int
	ModelDir                string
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
