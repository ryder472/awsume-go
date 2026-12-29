package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStopOnIdentityFailure(t *testing.T) {
	setup(t, fakeCreds)
	for _, reply := range []*http.Response{response(403, "PRIVATE"), response(200, "<GetCallerIdentityResponse><GetCallerIdentityResult/></GetCallerIdentityResponse>")} {
		calls := 0
		err := run(t.Context(), []string{"--profile", "work", "--open"}, transport(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls > 1 || r.PostFormValue("Action") != "GetCallerIdentity" {
				t.Fatal("continued after failed identity check")
			}
			return reply, nil
		}), func(string) error { return errors.New("unexpected open") })
		if calls != 1 || err == nil || !strings.Contains(err.Error(), "GetCallerIdentity") || strings.Contains(err.Error(), "PRIVATE") {
			t.Fatal("expected safe identity failure")
		}
	}
}
func TestBrowser(t *testing.T) {
	setup(t, fakeCreds)
	for _, tc := range []struct {
		name         string
		launch, fail bool
	}{
		{"check only", false, false}, {"open", true, false}, {"opener failed", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"--profile", "work"}
			if tc.launch {
				args = append(args, "--open")
			}
			calls, opened := 0, 0
			err := run(t.Context(), args, transport(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					return response(200, identity), nil
				}
				if !strings.Contains(r.PostFormValue("Session"), "work-token") {
					t.Fatal("wrong session")
				}
				return response(200, `{"SigninToken":"PRIVATE"}`), nil
			}), func(link string) error {
				opened++
				if !strings.Contains(link, "SigninToken=PRIVATE") {
					t.Fatal("wrong link")
				}
				if tc.fail {
					return errors.New(link)
				}
				return nil
			})
			if calls != 2 || opened > 1 || (opened == 1) != tc.launch {
				t.Fatal("unexpected browser or network calls")
			}
			if (err != nil) != tc.fail || (err != nil && strings.Contains(err.Error(), "PRIVATE")) {
				t.Fatal("unsafe launch result")
			}
		})
	}
}

func TestExplicitProfile(t *testing.T) {
	setup(t, fakeCreds)
	for _, args := range [][]string{nil, {"--open"}, {"--profile", "work", "unexpected"}, {"--profile", " "}} {
		err := run(t.Context(), args, transport(func(*http.Request) (*http.Response, error) {
			t.Fatal("unexpected request")
			return nil, nil
		}), nil)
		if err == nil || !strings.Contains(err.Error(), "--profile") {
			t.Fatal("expected usage error")
		}
	}
}
func TestOpenBrowser(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("requires macOS or Linux")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	const link = "https://example.invalid/?a=1&b=2"
	script := "#!/bin/sh\n[ \"$#\" = 1 ] && [ \"$1\" = '" + link + "' ]\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err := openBrowser(link); err != nil {
		t.Fatal(err)
	}
}
