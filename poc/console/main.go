package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func run(ctx context.Context, args []string, tr http.RoundTripper, open func(string) error) error {
	fs := flag.NewFlagSet("console", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name := fs.String("profile", "", "AWS profile")
	launch := fs.Bool("open", false, "open browser")
	if fs.Parse(args) != nil || fs.NArg() != 0 || strings.TrimSpace(*name) == "" {
		return errors.New("usage: console --profile NAME [--open]")
	}
	c, err := verify(ctx, *name, tr)
	if err != nil {
		return err
	}
	link, err := loginURL(ctx, c, tr)
	if err != nil {
		return err
	}
	if *launch && open(link) != nil {
		return errors.New("browser launch failed")
	}
	return nil
}

func openBrowser(link string) error {
	var name string
	switch runtime.GOOS {
	case "darwin":
		name = "open"
	case "linux":
		name = "xdg-open"
	default:
		return errors.New("unsupported OS")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, link).Run()
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	err := run(ctx, os.Args[1:], nil, openBrowser)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("OK: credential_process, GetCallerIdentity, getSigninToken")
}
