package provider

import "context"

// SpeechClient converts audio file to text
type SpeechClient interface {
	Transcribe(ctx context.Context, filePath string) (string, error)
}

// LLMClient makes summary and answers questions
type LLMClient interface {
	Summarize(ctx context.Context, text string) (string, error)
	Answer(ctx context.Context, question string, material string) (string, error)
}
