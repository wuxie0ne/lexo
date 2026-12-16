package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wuxie0ne/english-learner/internal/memo"
	"html"
	"io"
	"net/http"
	"strings"
)

func (p *Player) PlayAzure(key, region, voice, text string, rate float64) error {
	if region == "" {
		region = "chinaeast2"
	}
	switch region {
	case "chinaeast2", "chinanorth2", "chinanorth3":
	default:
		return errors.New("无效的语音区域")
	}
	if voice == "" {
		voice = "en-US-JennyNeural"
	}
	if rate < 0.5 || rate > 2 {
		rate = 1
	}
	body := fmt.Sprintf(`<speak version="1.0" xmlns="http://www.w3.org/2001/10/synthesis" xml:lang="en-US"><voice name="%s"><prosody rate="%.2f">%s</prosody></voice></speak>`, html.EscapeString(voice), rate, html.EscapeString(text))
	k := memo.Hash("speech", key, region, body)
	return p.run(false, func(ctx context.Context) error {
		if pcm := audioCache.Get(k); pcm != nil {
			return playPCM(ctx, bytes.NewReader(pcm))
		}
		req, err := http.NewRequestWithContext(ctx, "POST", "https://"+region+".tts.speech.azure.cn/cognitiveservices/v1", strings.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/ssml+xml")
		req.Header.Set("X-Microsoft-OutputFormat", "raw-24khz-16bit-mono-pcm")
		req.Header.Set("Ocp-Apim-Subscription-Key", key)
		res, err := httpClient.Do(req)
		if err != nil {
			return errors.New("语音连接失败")
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return fmt.Errorf("Azure 语音 HTTP %d", res.StatusCode)
		}
		var buf bytes.Buffer
		if err = playPCM(ctx, io.TeeReader(io.LimitReader(res.Body, maxPCM+1), &buf)); err != nil {
			return err
		}
		if buf.Len() == 0 || buf.Len()%2 != 0 || buf.Len() > maxPCM {
			return errors.New("音频不完整")
		}
		audioCache.Put(k, buf.Bytes())
		return nil
	})
}

func (p *Player) PlayLocalVoice(text string, rate float64) error {
	body, _ := json.Marshal(map[string]any{"text": text, "rate": rate})
	k := memo.Hash("kokoro", string(body))
	return p.run(false, func(ctx context.Context) error {
		if pcm := audioCache.Get(k); pcm != nil {
			return playPCM(ctx, bytes.NewReader(pcm))
		}
		req, err := http.NewRequestWithContext(ctx, "POST", "http://127.0.0.1:18463/speech", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := httpClient.Do(req)
		if err != nil {
			return errors.New("请启动本地语音服务")
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return fmt.Errorf("Kokoro HTTP %d", res.StatusCode)
		}
		var buf bytes.Buffer
		if err = playPCM(ctx, io.TeeReader(io.LimitReader(res.Body, maxPCM+1), &buf)); err != nil {
			return err
		}
		if buf.Len() == 0 || buf.Len()%2 != 0 || buf.Len() > maxPCM {
			return errors.New("音频不完整")
		}
		audioCache.Put(k, buf.Bytes())
		return nil
	})
}

// PlayManaged keeps local inference under the same cancellation policy as cloud playback.
func (p *Player) PlayManaged(text string, rate float64, synth func(context.Context, string, float64) ([]byte, error)) error {
	k := memo.Hash("managed-kokoro", text, fmt.Sprint(rate))
	return p.run(false, func(ctx context.Context) error {
		pcm := audioCache.Get(k)
		if pcm == nil {
			var err error
			pcm, err = synth(ctx, text, rate)
			if err != nil {
				return err
			}
			audioCache.Put(k, pcm)
		}
		return playPCM(ctx, bytes.NewReader(pcm))
	})
}
