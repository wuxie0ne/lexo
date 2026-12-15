package speech

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/wuxie0ne/english-learner/internal/memo"
)

const endpoint = "https://api.xiaomimimo.com/v1/chat/completions"
const modelID = "mimo-v2.5-tts"
const maxPCM = 16 << 20

var audioCache = memo.New(64, 32<<20)
var httpClient = &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
var badAudio = errors.New("MiMo 音频不完整，请重试")

type MiMo struct{ Key, Voice, Style string }

func (m MiMo) Synthesize(ctx context.Context, text string) ([]byte, error) {
	if strings.TrimSpace(m.Key) == "" || strings.TrimSpace(text) == "" {
		return nil, errors.New("缺少 MiMo 密钥或文本")
	}
	if m.Voice == "" {
		m.Voice = "Chloe"
	}
	if m.Style == "" {
		m.Style = "Read naturally and clearly, at a moderate pace for a language learner."
	}
	key := memo.Hash(endpoint, modelID, m.Key, m.Voice, m.Style, text)
	if audio := audioCache.Get(key); audio != nil {
		return audio, nil
	}
	body, _ := json.Marshal(map[string]any{
		"model": modelID, "stream": true,
		"messages": []map[string]string{{"role": "user", "content": m.Style}, {"role": "assistant", "content": text}},
		"audio":    map[string]string{"format": "pcm16", "voice": m.Voice}})
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+m.Key)
	req.Header.Set("Content-Type", "application/json")
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, errors.New("MiMo 连接失败或超时")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("MiMo HTTP %d", res.StatusCode)
	}
	wav, err := readAudio(bufio.NewScanner(res.Body))
	if err != nil {
		return nil, err
	}
	audioCache.Put(key, wav)
	return wav, nil
}

func readAudio(sc *bufio.Scanner) ([]byte, error) {
	sc.Buffer(make([]byte, 65536), 8<<20)
	b := make([]byte, 44)
	done := false
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		value := strings.TrimSpace(line[5:])
		if value == "[DONE]" {
			done = true
			break
		}
		var chunk struct {
			Error   json.RawMessage
			Choices []struct {
				Delta  struct{ Audio struct{ Data string } }
				Finish string `json:"finish_reason"`
			}
		}
		if json.Unmarshal([]byte(value), &chunk) != nil || (len(chunk.Error) > 0 && string(chunk.Error) != "null") {
			return nil, badAudio
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		if choice.Finish != "" && choice.Finish != "stop" {
			return nil, badAudio
		}
		data, err := base64.StdEncoding.DecodeString(choice.Delta.Audio.Data)
		if err != nil || len(b)+len(data) > maxPCM+44 {
			return nil, badAudio
		}
		b = append(b, data...)
	}
	if !done || sc.Err() != nil || len(b) == 44 || len(b)%2 != 0 {
		return nil, badAudio
	}
	copy(b, "RIFF")
	copy(b[8:], "WAVEfmt ")
	copy(b[36:], "data")
	le := binary.LittleEndian
	le.PutUint32(b[4:], uint32(len(b)-8))
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1)
	le.PutUint16(b[22:], 1)
	le.PutUint32(b[24:], 24000)
	le.PutUint32(b[28:], 48000)
	le.PutUint16(b[32:], 2)
	le.PutUint16(b[34:], 16)
	le.PutUint32(b[40:], uint32(len(b)-44))
	return b, nil
}

func (p *Player) PlayMiMo(m MiMo, text string, repeat bool) error {
	var wav []byte
	return p.run(repeat, func(ctx context.Context) error {
		if wav == nil {
			var err error
			wav, err = m.Synthesize(ctx, text)
			if err != nil {
				return err
			}
		}
		if err := playWAV(ctx, wav); err != nil {
			return errors.New("音频播放失败")
		}
		return nil
	})
}

func playWAV(ctx context.Context, wav []byte) error {
	if runtime.GOOS == "darwin" {
		f, err := os.CreateTemp("", "lexo-*.wav")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, err = f.Write(wav)
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
		return exec.CommandContext(ctx, "/usr/bin/afplay", f.Name()).Run()
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `$ErrorActionPreference='Stop'; $m=New-Object IO.MemoryStream; [Console]::OpenStandardInput().CopyTo($m); $m.Position=0; $p=New-Object System.Media.SoundPlayer; $p.Stream=$m; $p.PlaySync(); $p.Dispose(); $m.Dispose()`)
	configureSpeechProcess(cmd)
	cmd.Stdin = bytes.NewReader(wav)
	return cmd.Run()
}
