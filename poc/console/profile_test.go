package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const profiles = `[profile work]
credential_process = creds get --credential work --format credential-process
region = ap-northeast-1

[profile dev]
source_profile = work
role_arn = arn:aws:iam::111111111111:role/Dev
`
const fakeCreds = `test "$*" = 'get --credential work --format credential-process' || exit 1
echo '{"Version":1,"AccessKeyId":"WORK","SecretAccessKey":"secret","SessionToken":"work-token","Expiration":"2099-01-01T00:00:00Z"}'
`

func setup(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	for name, data := range map[string]string{"config": profiles, "credentials": "", "creds": "#!/bin/sh\n" + script} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(dir, "config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(dir, "credentials"))
	t.Setenv("AWS_ACCESS_KEY_ID", "WRONG")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "WRONG")
}

const identity = `<GetCallerIdentityResponse><GetCallerIdentityResult><Account>111111111111</Account><Arn>arn:aws:sts::111111111111:assumed-role/Dev/session</Arn><UserId>USER</UserId></GetCallerIdentityResult></GetCallerIdentityResponse>`

func TestWork(t *testing.T) {
	setup(t, fakeCreds)
	calls := 0
	c, err := verify(t.Context(), "work", transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "sts.ap-northeast-1.amazonaws.com" || r.PostFormValue("Action") != "GetCallerIdentity" || !strings.Contains(r.Header.Get("Authorization"), "Credential=WORK/") || r.Header.Get("X-Amz-Security-Token") != "work-token" {
			t.Fatal("wrong STS identity request")
		}
		return response(200, identity), nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || c.SessionToken != "work-token" {
		t.Fatal("expected verified work credentials")
	}
}

func TestDev(t *testing.T) {
	setup(t, fakeCreds)
	calls := 0
	c, err := verify(t.Context(), "dev", transport(func(r *http.Request) (*http.Response, error) {
		calls++
		switch r.PostFormValue("Action") {
		case "AssumeRole":
			if r.Header.Get("X-Amz-Security-Token") != "work-token" || r.PostFormValue("RoleArn") != "arn:aws:iam::111111111111:role/Dev" || r.PostForm.Has("DurationSeconds") {
				t.Fatal("wrong role request")
			}
			return response(200, assumed), nil
		case "GetCallerIdentity":
			if r.Header.Get("X-Amz-Security-Token") != "dev-token" {
				t.Fatal("wrong identity")
			}
			return response(200, identity), nil
		}
		t.Fatal("unexpected call")
		return nil, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || c.SessionToken != "dev-token" {
		t.Fatal("expected verified role session")
	}
}

func TestNoFallback(t *testing.T) {
	for _, tc := range []struct{ name, profile, script string }{
		{"missing", "absent", fakeCreds},
		{"invalid JSON", "work", "echo PRIVATE"},
		{"daemon stopped", "dev", "echo PRIVATE >&2; exit 1"},
		{"expired", "dev", strings.Replace(fakeCreds, "2099", "2000", 1)},
		{"long-term", "work", strings.Replace(fakeCreds, "work-token", "", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setup(t, tc.script)
			_, err := verify(t.Context(), tc.profile, transport(func(*http.Request) (*http.Response, error) {
				t.Fatal("unexpected network request")
				return nil, nil
			}))
			if err == nil || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("unsafe provider failure")
			}
		})
	}
}

func TestUnsupportedProfiles(t *testing.T) {
	setup(t, fakeCreds)
	for _, extra := range []string{"duration_seconds = 3600", "mfa_serial = device", "region = cn-north-1", "role_arn = arn:aws-cn:iam::111111111111:role/Dev"} {
		if err := os.WriteFile(os.Getenv("AWS_CONFIG_FILE"), []byte(profiles+"\n"+extra+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := verify(t.Context(), "dev", transport(func(*http.Request) (*http.Response, error) {
			t.Fatalf("unexpected request for %s", extra)
			return nil, nil
		}))
		if err == nil {
			t.Fatal("ignored unsupported options")
		}
	}
}

const assumed = `<AssumeRoleResponse><AssumeRoleResult><Credentials><AccessKeyId>DEV</AccessKeyId><SecretAccessKey>secret</SecretAccessKey><SessionToken>dev-token</SessionToken><Expiration>2099-01-01T00:00:00Z</Expiration></Credentials></AssumeRoleResult></AssumeRoleResponse>`

func TestWrongRole(t *testing.T) {
	setup(t, fakeCreds)
	for _, wrong := range []string{strings.ReplaceAll(identity, "111111111111", "222222222222"), strings.Replace(identity, "/Dev/", "/Other/", 1)} {
		_, err := verify(t.Context(), "dev", transport(func(r *http.Request) (*http.Response, error) {
			if r.PostFormValue("Action") == "AssumeRole" {
				return response(200, assumed), nil
			}
			return response(200, wrong), nil
		}))
		if err == nil {
			t.Fatal("accepted unexpected account or role")
		}
	}
}
