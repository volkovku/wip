package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const googleTranslate = "https://translate.google.com/translate_a/single?client=gtx&sl=auto&tl=ru&dt=t"

const (
	maxQueryBytes    = 4000
	maxResponseBytes = 1 << 20
)

func (d *Dashboard) russian(ctx context.Context, text string) (string, error) {
	body := url.Values{"q": {text}}.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, googleTranslate, strings.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := http.Client{
		Transport:     d.transport,
		Timeout:       12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", errors.New("translation failed")
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return "", err
	}
	var result []json.RawMessage
	var segments [][]json.RawMessage
	if len(raw) > maxResponseBytes || !utf8.Valid(raw) || json.Unmarshal(raw, &result) != nil || len(result) == 0 || json.Unmarshal(result[0], &segments) != nil || len(segments) == 0 {
		return "", errors.New("invalid translation")
	}
	var source, translated strings.Builder
	for _, segment := range segments {
		var part, original string
		if len(segment) < 2 || json.Unmarshal(segment[0], &part) != nil || part == "" ||
			json.Unmarshal(segment[1], &original) != nil || original == "" {
			return "", errors.New("invalid translation")
		}
		translated.WriteString(part)
		source.WriteString(original)
	}
	if source.String() != text {
		return "", errors.New("incomplete translation")
	}
	return translated.String(), nil
}
