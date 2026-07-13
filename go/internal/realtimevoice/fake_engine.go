// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
package realtimevoice

import (
	"fmt"
	"strings"
	"sync"
)

type FakeEngine struct {
	mu             sync.Mutex
	Started        bool
	Stopped        bool
	Interrupted    bool
	Format         AudioFormat
	PartialText    string
	CommitText     string
	AcceptedFrames int
	Synthesized    []string
}

func NewFakeEngine(commitText string) *FakeEngine {
	return &FakeEngine{PartialText: strings.TrimSpace(commitText), CommitText: strings.TrimSpace(commitText)}
}

func (e *FakeEngine) Start(format AudioFormat) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Started = true
	e.Format = format.WithDefaults()
	return nil
}

func (e *FakeEngine) AcceptAudio(frame []byte) ([]EngineTranscript, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.AcceptedFrames++
	if strings.TrimSpace(e.PartialText) == "" {
		return nil, nil
	}
	return []EngineTranscript{{Text: e.PartialText, Final: false}}, nil
}

func (e *FakeEngine) Commit() (EngineTranscript, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return EngineTranscript{Text: e.CommitText, Final: true}, nil
}

func (e *FakeEngine) Synthesize(text string) ([]byte, AudioFormat, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	text = strings.TrimSpace(text)
	e.Synthesized = append(e.Synthesized, text)
	return []byte(fmt.Sprintf("FAKE_WAV:%s", text)), AudioFormat{Encoding: AudioEncodingWAV, SampleRate: 24000, Channels: 1}, nil
}

func (e *FakeEngine) Interrupt() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Interrupted = true
	return nil
}

func (e *FakeEngine) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.Stopped = true
	return nil
}
