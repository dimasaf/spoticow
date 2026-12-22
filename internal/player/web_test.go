package player

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"spoticow/internal/testutil"
)

func TestChromeRegistration(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if InstallHost("../other") == nil {
		t.Fatal("accepted unrecognized browser")
	}
	if err := InstallHost("chrome"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(home, "Library/Application Support/Google/Chrome/NativeMessagingHosts/local.spoticow.json"))
	if err != nil {
		t.Fatal(err)
	}
	var host struct {
		Path    string
		Origins []string `json:"allowed_origins"`
	}
	exe, _ := os.Executable()
	if json.Unmarshal(b, &host) != nil || host.Path != exe || len(host.Origins) != 1 || host.Origins[0] != ExtensionOrigin {
		t.Fatal("wrong binary or caller access", host)
	}
}

func TestResolveHostPath(t *testing.T) {
	noStat := func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
	noLook := func(string) (string, error) { return "", errors.New("not found") }
	nixExe := "/nix/store/abc123-spoticow-0.1.0/bin/spoticow"
	evalToNix := func(p string) (string, error) {
		if p == "/run/current-system/sw/bin/spoticow" {
			return nixExe, nil
		}
		return p, nil
	}

	if got := resolveHostPath("/usr/local/bin/spoticow", noLook, noStat, evalToNix); got != "/usr/local/bin/spoticow" {
		t.Fatalf("non-nix path changed: %q", got)
	}

	lookStable := func(string) (string, error) { return "/run/current-system/sw/bin/spoticow", nil }
	if got := resolveHostPath(nixExe, lookStable, noStat, evalToNix); got != "/run/current-system/sw/bin/spoticow" {
		t.Fatalf("expected stable LookPath symlink, got %q", got)
	}

	// Untrusted PATH binary (not resolving into /nix/store/) must be ignored.
	lookEvil := func(string) (string, error) { return "/tmp/spoticow", nil }
	if got := resolveHostPath(nixExe, lookEvil, noStat, evalToNix); got != nixExe {
		t.Fatalf("accepted untrusted PATH binary: %q", got)
	}

	lookNix := func(string) (string, error) { return nixExe, nil }
	statSystem := func(p string) (os.FileInfo, error) {
		if p == "/run/current-system/sw/bin/spoticow" {
			return nil, nil
		}
		return nil, os.ErrNotExist
	}
	if got := resolveHostPath(nixExe, lookNix, statSystem, evalToNix); got != "/run/current-system/sw/bin/spoticow" {
		t.Fatalf("expected fallback system symlink, got %q", got)
	}
}

func TestSetupAutoDetectAndExtract(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// Simulate Chrome and Arc installed.
	for _, rel := range []string{"Library/Application Support/Google/Chrome", "Library/Application Support/Arc/User Data"} {
		if err := os.MkdirAll(filepath.Join(home, rel), 0700); err != nil {
			t.Fatal(err)
		}
	}

	extFS := fstest.MapFS{
		"manifest.json": {Data: []byte(`{"name":"Spoticow"}`)},
		"worker.js":     {Data: []byte(`console.log("ok")`)},
	}

	if err := Setup(extFS, "", false); err != nil {
		t.Fatalf("Setup failed: %v", err)
	}

	for _, name := range []string{"manifest.json", "worker.js"} {
		if _, err := os.Stat(filepath.Join(home, ".spoticow/extension", name)); err != nil {
			t.Fatalf("missing extracted %s: %v", name, err)
		}
	}
	for _, hostFile := range []string{
		"Library/Application Support/Google/Chrome/NativeMessagingHosts/local.spoticow.json",
		"Library/Application Support/Arc/User Data/NativeMessagingHosts/local.spoticow.json",
	} {
		if _, err := os.Stat(filepath.Join(home, hostFile)); err != nil {
			t.Fatalf("missing host manifest %s: %v", hostFile, err)
		}
	}
}

func TestRelayMultipleClients(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "spoticow-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	t.Setenv("HOME", home)

	path, err := socketPath()
	if err != nil {
		t.Fatal(err)
	}
	host, browser := net.Pipe()
	defer host.Close()
	defer browser.Close()
	browser.SetDeadline(time.Now().Add(5 * time.Second))

	done := make(chan error, 1)
	go func() { done <- listenRelay(t.Context(), path, host, host, 3*time.Second) }()

	// Wait briefly for relay socket to appear.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("player.sock mode = %04o, err = %v; want 0600", info.Mode().Perm(), err)
	}

	tuiClient, err := NewWebClient()
	if err != nil {
		t.Fatal(err)
	}
	defer tuiClient.Close()
	barClient, err := NewWebClient()
	if err != nil {
		t.Fatal(err)
	}
	defer barClient.Close()

	go func() {
		for _, want := range []string{`""`, `"next"`} {
			got, err := readFrame(browser)
			if err != nil || string(got) != want {
				return
			}
			reply := `{"id":"spotify:track:` + testutil.TrackID + `","title":"Rain","durationMS":180000,"positionMS":5000,"playing":true}`
			if want == `"next"` {
				reply = `{"id":"spotify:track:` + testutil.TrackID + `","title":"Sun","durationMS":180000,"positionMS":1000,"playing":true}`
			}
			_ = writeFrame(browser, []byte(reply))
		}
	}()

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	p1, err := barClient.Request(ctx, "")
	if err != nil || p1.Title != "Rain" || p1.Position != 5*time.Second {
		t.Fatalf("bar client: %+v %v", p1, err)
	}
	p2, err := tuiClient.Request(ctx, "next")
	if err != nil || p2.Title != "Sun" || p2.Position != time.Second {
		t.Fatalf("tui client: %+v %v", p2, err)
	}

	browser.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("relay did not stop after browser closed")
	}
}

func TestRelayUnansweredCommand(t *testing.T) {
	requests := make(chan relayReq, 1)
	requests <- relayReq{payload: []byte(`"next"`), reply: make(chan []byte, 1)}
	var sent bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- broker(t.Context(), requests, &sent, nil, 10*time.Millisecond)
	}()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal("stalled port not retired", err)
		}
	case <-time.After(time.Second):
		t.Fatal("relay stuck waiting for browser")
	}
	action, err := readFrame(&sent)
	if err != nil || string(action) != `"next"` || sent.Len() != 0 {
		t.Fatal("expected next exactly once", string(action), err)
	}
}

func TestWebCancelPendingRead(t *testing.T) {
	for _, quit := range []bool{false, true} {
		client, host := net.Pipe()
		web := &WebClient{conn: client}
		defer web.Close()
		defer host.Close()
		host.SetDeadline(time.Now().Add(2 * time.Second))
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			_, err := web.Request(ctx, "toggle")
			done <- err
		}()
		if action, err := readFrame(host); err != nil || string(action) != `"toggle"` {
			t.Fatal(string(action), err)
		}
		cancel()
		if quit {
			host.Close()
			web.Close()
		}
		select {
		case err := <-done:
			if !errors.Is(err, ErrWeb) || web.conn != nil {
				t.Fatal("cancelled session retained", err)
			}
		case <-time.After(time.Second):
			t.Fatal("pending read ignored cancellation")
		}
		if !quit && writeFrame(host, []byte(`{"title":"late"}`)) == nil {
			t.Fatal("cancelled connection accepted a late response")
		}
	}
}

func TestRelayRecoversStaleSocket(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "spoticow-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	t.Setenv("HOME", home)

	sockDir := filepath.Join(home, ".spoticow")
	if err := os.Mkdir(sockDir, 0700); err != nil {
		t.Fatal(err)
	}
	staleSock := filepath.Join(sockDir, "player.sock")
	if err := os.WriteFile(staleSock, nil, 0600); err != nil {
		t.Fatal(err)
	}

	host, browser := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- listenRelay(t.Context(), staleSock, host, host, time.Second) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		c, err := net.Dial("unix", staleSock)
		if err == nil {
			c.Close()
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	browser.Close()
	host.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("expected stale socket recovery, got error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("relay did not stop")
	}
}

func TestRelayRejectsInvalidPayloadAndCoalescesPolls(t *testing.T) {
	home, err := os.MkdirTemp("/tmp", "spoticow-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	t.Setenv("HOME", home)

	path, err := socketPath()
	if err != nil {
		t.Fatal(err)
	}
	host, browser := net.Pipe()
	defer host.Close()
	defer browser.Close()
	browser.SetDeadline(time.Now().Add(3 * time.Second))

	done := make(chan error, 1)
	go func() { done <- listenRelay(t.Context(), path, host, host, 2*time.Second) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Send malformed JSON and unknown action: neither may reach browser.
	for _, bad := range [][]byte{[]byte("not-json"), []byte(`"eval"`), []byte(`{"x":1}`)} {
		c, err := net.Dial("unix", path)
		if err != nil {
			t.Fatal(err)
		}
		_ = writeFrame(c, bad)
		_, rerr := readFrame(c)
		c.Close()
		if rerr == nil {
			t.Fatalf("relay accepted invalid payload %q", bad)
		}
	}

	// Two rapid read-only polls should coalesce into a single browser query.
	var browserQueries int
	go func() {
		for _, want := range []string{`""`, `"next"`} {
			got, err := readFrame(browser)
			if err != nil || string(got) != want {
				return
			}
			browserQueries++
			reply := `{"id":"spotify:track:` + testutil.TrackID + `","title":"Rain","durationMS":180000,"positionMS":5000,"playing":true}`
			if want == `"next"` {
				reply = `{"id":"spotify:track:` + testutil.TrackID + `","title":"Sun","durationMS":180000,"positionMS":1000,"playing":true}`
			}
			_ = writeFrame(browser, []byte(reply))
		}
	}()

	c1, err := NewWebClient()
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := NewWebClient()
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()

	p1, err := c1.Request(t.Context(), "")
	if err != nil || p1.Title != "Rain" {
		t.Fatalf("first poll: %+v %v", p1, err)
	}
	p2, err := c2.Request(t.Context(), "")
	if err != nil || p2.Title != "Rain" {
		t.Fatalf("coalesced poll: %+v %v", p2, err)
	}
	p3, err := c1.Request(t.Context(), "next")
	if err != nil || p3.Title != "Sun" {
		t.Fatalf("control command: %+v %v", p3, err)
	}

	browser.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if browserQueries != 2 {
		t.Fatalf("browserQueries = %d, want 2 (2 polls coalesced + 1 next)", browserQueries)
	}
}

func TestWebTimeoutDoesNotWipePlayback(t *testing.T) {
	client, host := net.Pipe()
	web := &WebClient{conn: client}
	defer web.Close()
	defer host.Close()

	go func() {
		_, _ = readFrame(host)
		// Intentionally do not reply so client hits DeadlineExceeded.
	}()

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := web.Request(ctx, "")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
	if NoPlayback(err) {
		t.Fatalf("transient timeout must not be classified as NoPlayback: %v", err)
	}
}
