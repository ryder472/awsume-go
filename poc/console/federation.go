package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
)

const federation = "https://signin.aws.amazon.com/federation"

func usable(c aws.Credentials) bool { return c.HasKeys() && c.SessionToken != "" && !c.Expired() }

func loginURL(ctx context.Context, c aws.Credentials, tr http.RoundTripper) (string, error) {
	if !usable(c) {
		return "", errors.New("temporary credentials required")
	}
	session, _ := json.Marshal(map[string]string{
		"sessionId":    c.AccessKeyID,
		"sessionKey":   c.SecretAccessKey,
		"sessionToken": c.SessionToken,
	})
	form := url.Values{"Action": {"getSigninToken"}, "Session": {string(session)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, federation, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := safeClient(tr)
	res, err := client.Do(req)
	if err != nil {
		return "", errors.New("federation request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("federation HTTP %d", res.StatusCode)
	}
	const limit = 64 << 10
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	var payload struct{ SigninToken string }
	if err != nil || len(data) > limit || json.Unmarshal(data, &payload) != nil || strings.TrimSpace(payload.SigninToken) == "" {
		return "", errors.New("invalid federation response")
	}
	query := url.Values{
		"Action":      {"login"},
		"Issuer":      {""},
		"Destination": {"https://console.aws.amazon.com/"},
		"SigninToken": {payload.SigninToken},
	}
	return federation + "?" + query.Encode(), nil
}

func safeClient(tr http.RoundTripper) *http.Client {
	return &http.Client{
		Transport:     tr,
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
