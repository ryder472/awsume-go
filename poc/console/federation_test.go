package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLongTermKeysStayLocal(t *testing.T) {
	credentials := aws.Credentials{AccessKeyID: "key", SecretAccessKey: "secret"}
	_, err := loginURL(context.Background(), credentials, transport(func(*http.Request) (*http.Response, error) {
		t.Fatal("sent long-term keys")
		return nil, nil
	}))
	if err == nil {
		t.Fatal("accepted long-term credentials")
	}
}
func temporary() aws.Credentials {
	return aws.Credentials{AccessKeyID: "key", SecretAccessKey: "s+&=", SessionToken: "tok/en"}
}
func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}
}
func TestExchange(t *testing.T) {
	raw, err := loginURL(t.Context(), temporary(), transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != "https://signin.aws.amazon.com/federation" || r.PostFormValue("Action") != "getSigninToken" || len(r.PostForm) != 2 {
			t.Fatal("unexpected federation request")
		}
		var s map[string]string
		if json.Unmarshal([]byte(r.PostFormValue("Session")), &s) != nil || s["sessionId"] != "key" || s["sessionKey"] != "s+&=" || s["sessionToken"] != "tok/en" {
			t.Fatal("wrong session")
		}
		return response(200, `{"SigninToken":"a+b&="}`), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "signin.aws.amazon.com" || u.Path != "/federation" || u.Query().Get("Action") != "login" || u.Query().Get("SigninToken") != "a+b&=" || u.Query().Get("Destination") != "https://console.aws.amazon.com/" || u.Query().Has("Session") {
		t.Fatal("invalid login URL")
	}
}

func TestRejectBeforeSending(t *testing.T) {
	expired := temporary()
	expired.CanExpire = true
	expired.Expires = time.Unix(1, 0)
	missing := temporary()
	missing.SecretAccessKey = ""
	for _, c := range []aws.Credentials{expired, missing} {
		_, err := loginURL(t.Context(), c, transport(func(*http.Request) (*http.Response, error) {
			t.Fatal("sent invalid session")
			return nil, nil
		}))
		if err == nil {
			t.Fatal("accepted invalid session")
		}
	}
}
func TestRejectUnsafeResponses(t *testing.T) {
	redirect := response(307, "")
	redirect.Header.Set("Location", "https://other.invalid/")
	for _, res := range []*http.Response{redirect, response(403, `{"SigninToken":"PRIVATE"}`), response(200, "PRIVATE"), response(200, "{}"), response(200, `{"SigninToken":"PRIVATE"}bad`)} {
		calls := 0
		raw, err := loginURL(t.Context(), temporary(), transport(func(*http.Request) (*http.Response, error) {
			calls++
			if calls > 1 {
				t.Fatal("redirect followed")
			}
			return res, nil
		}))
		if err == nil || raw != "" || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatal("unsafe response handling")
		}
	}
}
