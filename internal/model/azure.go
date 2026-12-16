package model

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wuxie0ne/english-learner/internal/memo"
	"io"
	"net/http"
	"strings"
	"unicode"
)

func (s Settings) azure(ctx context.Context, text string, testing bool) (string, error) {
	to := "zh-Hans"
	if strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		to = "en"
	}
	k := memo.Hash("azure", s.AzureRegion, s.AzureKey, to, text)
	if !testing {
		if b := translations.Get(k); b != nil {
			return string(b), nil
		}
	}
	body, _ := json.Marshal([]map[string]string{{"Text": text}})
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.translator.azure.cn/translate?api-version=3.0&to="+to, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Ocp-Apim-Subscription-Key", s.AzureKey)
	if s.AzureRegion != "" {
		req.Header.Set("Ocp-Apim-Subscription-Region", s.AzureRegion)
	}
	res, err := client.Do(req)
	if err != nil {
		return "", errors.New("翻译连接失败或超时")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("Azure 翻译 HTTP %d", res.StatusCode)
	}
	var result []struct{ Translations []struct{ Text string } }
	if json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&result) != nil || len(result) == 0 || len(result[0].Translations) == 0 || strings.TrimSpace(result[0].Translations[0].Text) == "" {
		return "", errors.New("翻译结果为空")
	}
	v := result[0].Translations[0].Text
	if !testing {
		translations.Put(k, []byte(v))
	}
	return v, nil
}
