//go:build !js

package main

import (
	"errors"

	"github.com/chzyer/readline"
)

// readlineAdapter adapts chzyer/readline to lineReader (native build).
type readlineAdapter struct {
	rl *readline.Instance
}

func newLineReader(prompt string) (lineReader, error) {
	rl, err := readline.NewEx(&readline.Config{Prompt: prompt})
	if err != nil {
		return nil, err
	}
	return &readlineAdapter{rl: rl}, nil
}

func (a *readlineAdapter) Readline() (string, error) {
	line, err := a.rl.Readline()
	if errors.Is(err, readline.ErrInterrupt) {
		return line, errInterrupt
	}
	return line, err
}

func (a *readlineAdapter) SetPrompt(prompt string) { a.rl.SetPrompt(prompt) }

func (a *readlineAdapter) SaveHistory(line string) { a.rl.SaveHistory(line) }

func (a *readlineAdapter) Close() error { return a.rl.Close() }
