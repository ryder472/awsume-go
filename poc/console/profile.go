package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/arn"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials/processcreds"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

func sharedFiles(o *config.LoadSharedConfigOptions) {
	if path := os.Getenv("AWS_CONFIG_FILE"); path != "" {
		o.ConfigFiles = []string{path}
	}
	if path := os.Getenv("AWS_SHARED_CREDENTIALS_FILE"); path != "" {
		o.CredentialsFiles = []string{path}
	}
}

func process(ctx context.Context, command string) (aws.Credentials, error) {
	builder := processcreds.DefaultNewCommandBuilder{Args: []string{command}}
	provider := processcreds.NewProviderCommand(processcreds.NewCommandBuilderFunc(func(ctx context.Context) (*exec.Cmd, error) {
		cmd, err := builder.NewCommand(ctx)
		if err == nil {
			cmd.Stderr = io.Discard
		}
		return cmd, err
	}))
	return provider.Retrieve(ctx)
}

func stsClient(region string, c aws.Credentials, tr http.RoundTripper) *sts.Client {
	return sts.NewFromConfig(aws.Config{
		Region:           region,
		HTTPClient:       safeClient(tr),
		RetryMaxAttempts: 1,
		Credentials:      aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) { return c, nil }),
	})
}

func loadProfile(ctx context.Context, name string) (config.SharedConfig, string, error) {
	p, err := config.LoadSharedConfigProfile(ctx, name, sharedFiles)
	if err != nil {
		return p, "", errors.New("load profile failed")
	}
	source := &p
	if p.Source != nil {
		source = p.Source
		if p.Region == "" {
			p.Region = source.Region
		}
	}
	if source.CredentialProcess == "" || source.RoleARN != "" || source.Credentials.HasKeys() ||
		(p.Source != nil && !strings.HasPrefix(p.RoleARN, "arn:aws:iam::")) {
		return p, "", errors.New("expected credential_process or one commercial role via source_profile")
	}
	if p.MFASerial != "" || p.RoleDurationSeconds != nil || p.ExternalID != "" || p.RoleSessionName != "" {
		return p, "", errors.New("unsupported role options")
	}
	if p.Region == "" {
		p.Region = "us-east-1"
	}
	if strings.HasPrefix(p.Region, "cn-") || strings.HasPrefix(p.Region, "us-gov-") ||
		strings.Contains(p.Region, "-iso") || strings.HasPrefix(p.Region, "eusc-") {
		return p, "", errors.New("commercial regions only")
	}
	return p, source.CredentialProcess, nil
}

func verify(ctx context.Context, name string, tr http.RoundTripper) (aws.Credentials, error) {
	var empty aws.Credentials
	p, command, err := loadProfile(ctx, name)
	if err != nil {
		return empty, err
	}
	c, err := process(ctx, command)
	if err != nil || !usable(c) {
		return empty, errors.New("credential_process failed")
	}
	if p.RoleARN != "" {
		c, err = assume(ctx, p, c, tr)
		if err != nil {
			return empty, err
		}
	}
	if !usable(c) {
		return empty, errors.New("invalid role session")
	}
	id, err := stsClient(p.Region, c, tr).GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil || aws.ToString(id.Account) == "" || !strings.HasPrefix(aws.ToString(id.Arn), "arn:aws:") {
		return empty, errors.New("GetCallerIdentity failed")
	}
	if p.RoleARN != "" {
		role, parseErr := arn.Parse(p.RoleARN)
		prefix := "arn:aws:sts::" + role.AccountID + ":assumed-role/" + path.Base(role.Resource) + "/"
		if parseErr != nil || aws.ToString(id.Account) != role.AccountID || !strings.HasPrefix(aws.ToString(id.Arn), prefix) {
			return empty, errors.New("GetCallerIdentity: unexpected account or role")
		}
	}
	return c, nil
}

func assume(ctx context.Context, p config.SharedConfig, source aws.Credentials, tr http.RoundTripper) (aws.Credentials, error) {
	// The SDK's standard role provider sets DurationSeconds even with a temporary source.
	result, err := stsClient(p.Region, source, tr).AssumeRole(ctx, &sts.AssumeRoleInput{
		RoleArn: &p.RoleARN, RoleSessionName: aws.String("awsume-go-console"),
	})
	if err != nil || result.Credentials == nil {
		return aws.Credentials{}, errors.New("AssumeRole failed")
	}
	c := result.Credentials
	return aws.Credentials{
		AccessKeyID:     aws.ToString(c.AccessKeyId),
		SecretAccessKey: aws.ToString(c.SecretAccessKey),
		SessionToken:    aws.ToString(c.SessionToken),
		CanExpire:       true,
		Expires:         aws.ToTime(c.Expiration),
	}, nil
}
