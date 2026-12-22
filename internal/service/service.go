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

	"spoticow/internal/player"
	"spoticow/internal/sketchybar"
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

func ensureLogDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Library/Logs/spoticow")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", errors.New("Directory ~/Library/Logs/spoticow must be private (0700).")
	}
	return dir, nil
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

func renderPlist(exe, logDir string, opts Options) string {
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
	b.WriteString("\t<key>LowPriorityBackgroundIO</key>\n\t<true/>\n")
	if logDir != "" {
		b.WriteString("\t<key>StandardOutPath</key>\n\t<string>" + xmlEscape(filepath.Join(logDir, "sketchybar.out.log")) + "</string>\n")
		b.WriteString("\t<key>StandardErrorPath</key>\n\t<string>" + xmlEscape(filepath.Join(logDir, "sketchybar.err.log")) + "</string>\n")
	}
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".spoticow-plist-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(perm); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func domainTarget() string {
	return "gui/" + strconv.Itoa(os.Getuid())
}

func Enable(opts Options) error {
	if runtime.GOOS != "darwin" {
		return errors.New("Background service management is only supported on macOS.")
	}
	if opts.BarItem != "" {
		if err := sketchybar.ValidateItem(opts.BarItem); err != nil {
			return err
		}
	}
	exe, err := player.StableExecutable()
	if err != nil {
		return err
	}
	logDir, err := ensureLogDir()
	if err != nil {
		return err
	}
	path, err := plistPath()
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, []byte(renderPlist(exe, logDir, opts)), 0600); err != nil {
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
