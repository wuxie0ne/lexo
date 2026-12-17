package speech

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

const initVoice = `Add-Type -AssemblyName System.Speech; $s=New-Object System.Speech.Synthesis.SpeechSynthesizer; [Console]::OutputEncoding=[Text.Encoding]::UTF8; `

func powershell(ctx context.Context, script string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", initVoice+script)
	configureSpeechProcess(cmd)
	return cmd
}
func Voices(parent context.Context) []string {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "/usr/bin/say", "-v", "?")
	} else {
		cmd = powershell(ctx, `$s.GetInstalledVoices() | ForEach-Object { $_.VoiceInfo.Name }`)
	}
	data, err := cmd.Output()
	names := []string{}
	if err != nil {
		return names
	}
	for _, line := range strings.Split(string(data), "\n") {
		name := strings.TrimSpace(line)
		if runtime.GOOS == "darwin" {
			left, _, _ := strings.Cut(name, "#")
			parts := strings.Fields(left)
			if len(parts) < 2 {
				continue
			}
			name = strings.Join(parts[:len(parts)-1], " ")
		}
		if name != "" {
			names = append(names, name)
		}
	}
	return names
}

type Player struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	closed bool
	active sync.WaitGroup
}

// Close stops playback and waits for any outstanding child processes to exit.
func (p *Player) Close() {
	p.mu.Lock()
	p.closed = true
	if p.cancel != nil {
		p.cancel()
	}
	p.mu.Unlock()
	p.active.Wait()
}

func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

func (p *Player) Play(text, voice string, rate float64, repeat bool) error {
	return p.run(repeat, func(ctx context.Context) error {
		if rate < 0.5 || rate > 2 {
			rate = 1
		}
		var cmd *exec.Cmd
		if runtime.GOOS == "darwin" {
			args := []string{"-r", fmt.Sprint(int(180 * rate))}
			if voice != "" {
				args = append(args, "-v", voice)
			}
			cmd = exec.CommandContext(ctx, "/usr/bin/say", args...)
		} else {
			cmd = powershell(ctx, `$ErrorActionPreference='Stop'; [Console]::InputEncoding=[Text.Encoding]::UTF8; if ($env:LEXO_VOICE) { $s.SelectVoice($env:LEXO_VOICE) }; $s.Rate=[int]$env:LEXO_RATE; $s.Speak([Console]::In.ReadToEnd())`)
			cmd.Env = append(os.Environ(), "LEXO_VOICE="+voice, fmt.Sprintf("LEXO_RATE=%d", int((rate-1)*8)))
		}
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err != nil {
			return errors.New("本地朗读失败，请检查系统语音")
		}
		return nil
	})
}
func (p *Player) run(repeat bool, speak func(context.Context) error) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return context.Canceled
	}
	p.active.Add(1)
	defer p.active.Done()
	if p.cancel != nil {
		p.cancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	p.cancel = cancel
	p.mu.Unlock()
	defer cancel()
	for {
		err := speak(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		if !repeat {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(500 * time.Millisecond):
		}
	}
}
