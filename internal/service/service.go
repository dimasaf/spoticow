package service

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const Label = "local.spoticow.sketchybar"

type Options struct {
	Desktop bool
	BarItem string
	Offset  time.Duration
}

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library/LaunchAgents", Label+".plist"), nil
}

func buildArgs(exe string, opts Options) []string {
	args := []string{exe, "--sketchybar"}
	if opts.Desktop {
		args = append(args, "--desktop")
	}
	if opts.BarItem != "" {
		args = append(args, "--bar-item", opts.BarItem)
	}
	if opts.Offset != 0 {
		args = append(args, "--offset", opts.Offset.String())
	}
	return args
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func renderPlist(exe string, opts Options) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n<dict>\n")
	b.WriteString("\t<key>Label</key>\n\t<string>" + xmlEscape(Label) + "</string>\n")
	b.WriteString("\t<key>ProgramArguments</key>\n\t<array>\n")
	for _, arg := range buildArgs(exe, opts) {
		b.WriteString("\t\t<string>" + xmlEscape(arg) + "</string>\n")
	}
	b.WriteString("\t</array>\n")
	b.WriteString("\t<key>RunAtLoad</key>\n\t<true/>\n")
	b.WriteString("\t<key>KeepAlive</key>\n\t<true/>\n")
	b.WriteString("\t<key>StandardOutPath</key>\n\t<string>/tmp/spoticow-sketchybar.out.log</string>\n")
	b.WriteString("\t<key>StandardErrorPath</key>\n\t<string>/tmp/spoticow-sketchybar.err.log</string>\n")
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

func domainTarget() string {
	return "gui/" + strconv.Itoa(os.Getuid())
}

func Enable(opts Options) error {
	if runtime.GOOS != "darwin" {
		return errors.New("Background service management is only supported on macOS.")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	path, err := plistPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(renderPlist(exe, opts)), 0644); err != nil {
		return err
	}
	domain := domainTarget()
	// Unload existing instance if already loaded.
	_ = exec.Command("/bin/launchctl", "bootout", domain+"/"+Label).Run()
	out, err := exec.Command("/bin/launchctl", "bootstrap", domain, path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to start LaunchAgent: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	fmt.Println("Spoticow background service enabled:", path)
	return nil
}

func Disable() error {
	if runtime.GOOS != "darwin" {
		return errors.New("Background service management is only supported on macOS.")
	}
	path, err := plistPath()
	if err != nil {
		return err
	}
	_ = exec.Command("/bin/launchctl", "bootout", domainTarget()+"/"+Label).Run()
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	fmt.Println("Spoticow background service disabled.")
	return nil
}

func Status() error {
	if runtime.GOOS != "darwin" {
		return errors.New("Background service management is only supported on macOS.")
	}
	path, err := plistPath()
	if err != nil {
		return err
	}
	_, statErr := os.Stat(path)
	installed := statErr == nil
	running := exec.Command("/bin/launchctl", "print", domainTarget()+"/"+Label).Run() == nil
	switch {
	case installed && running:
		fmt.Println("Spoticow background service: enabled (running)")
	case installed:
		fmt.Println("Spoticow background service: enabled (not currently loaded)")
	case running:
		fmt.Println("Spoticow background service: running (externally managed, e.g. nix-darwin)")
	default:
		fmt.Println("Spoticow background service: disabled")
	}
	return nil
}
