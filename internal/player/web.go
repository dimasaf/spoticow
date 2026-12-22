package player

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

const ExtensionOrigin = "chrome-extension://cfdpnihpepdlpmkmlolhobgaacecolae/"
const hostName = "local.spoticow"

var ErrWeb = errors.New("Open open.spotify.com, then click the Spoticow extension. Not installed? Run spoticow --help.")

var browserProfiles = map[string]string{
	"chrome":   "Google/Chrome",
	"brave":    "BraveSoftware/Brave-Browser",
	"edge":     "Microsoft Edge",
	"arc":      "Arc/User Data",
	"chromium": "Chromium",
}

func resolveHostPath(exe string, lookPath func(string) (string, error), stat func(string) (os.FileInfo, error)) string {
	if !strings.HasPrefix(exe, "/nix/store/") {
		return exe
	}
	if p, err := lookPath("spoticow"); err == nil && p != "" && !strings.HasPrefix(p, "/nix/store/") {
		return p
	}
	candidates := []string{
		"/run/current-system/sw/bin/spoticow",
	}
	if user := os.Getenv("USER"); user != "" {
		candidates = append(candidates, filepath.Join("/etc/profiles/per-user", user, "bin/spoticow"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".nix-profile/bin/spoticow"))
	}
	for _, c := range candidates {
		if _, err := stat(c); err == nil {
			return c
		}
	}
	return exe
}

func hostExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return resolveHostPath(exe, exec.LookPath, os.Stat), nil
}

func installHostAt(home, browser, exe string) (string, error) {
	profile, ok := browserProfiles[browser]
	if !ok {
		return "", errors.New("Choose one of: chrome, brave, edge, arc, or chromium.")
	}
	dir := filepath.Join(home, "Library/Application Support", profile, "NativeMessagingHosts")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	file := filepath.Join(dir, hostName+".json")
	data, err := json.Marshal(map[string]any{
		"name":            hostName,
		"description":     "Spoticow for Spotify Web",
		"type":            "stdio",
		"path":            exe,
		"allowed_origins": []string{ExtensionOrigin},
	})
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(file, data, 0600); err != nil {
		return "", err
	}
	return file, nil
}

func InstallHost(browser string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	exe, err := hostExecutable()
	if err != nil {
		return err
	}
	file, err := installHostAt(home, browser, exe)
	if err != nil {
		return err
	}
	fmt.Println("Registered Spoticow host:", file)
	fmt.Println("Binary path:", exe)
	fmt.Println("Load the extension folder via Load unpacked, then click Spoticow once on an open.spotify.com tab.")
	return nil
}

func extractExtension(extFS fs.FS, destDir string) error {
	if err := os.MkdirAll(destDir, 0700); err != nil {
		return err
	}
	for _, name := range []string{"manifest.json", "worker.js"} {
		data, err := fs.ReadFile(extFS, name)
		if err != nil {
			return fmt.Errorf("failed to read embedded %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(destDir, name), data, 0644); err != nil {
			return err
		}
	}
	return nil
}

func detectBrowsers(home string) []string {
	var found []string
	for name, profile := range browserProfiles {
		dir := filepath.Join(home, "Library/Application Support", profile)
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			found = append(found, name)
		}
	}
	sort.Strings(found)
	return found
}

// Setup extracts the embedded browser extension to ~/.spoticow/extension and
// registers the Native Messaging host for the specified browser (or all
// detected Chromium browsers when browser is empty).
func Setup(extFS fs.FS, browser string, openFinder bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	exe, err := hostExecutable()
	if err != nil {
		return err
	}

	extDir := filepath.Join(home, ".spoticow", "extension")
	if err := extractExtension(extFS, extDir); err != nil {
		return err
	}

	var targets []string
	if browser != "" {
		targets = []string{browser}
	} else {
		targets = detectBrowsers(home)
	}
	if len(targets) == 0 {
		return fmt.Errorf("Extension extracted to %s, but no supported Chromium browser was detected. Run: spoticow setup <chrome|brave|arc|edge|chromium>", extDir)
	}

	for _, b := range targets {
		if _, err := installHostAt(home, b, exe); err != nil {
			return err
		}
	}

	fmt.Println("Extension extracted to:", extDir)
	fmt.Println("Registered Native Messaging host for:", strings.Join(targets, ", "))
	fmt.Println("Binary path:", exe)
	fmt.Println()
	fmt.Println("Next steps:")
	fmt.Println("  1. Open chrome://extensions (or your browser's Extensions page) and enable Developer mode.")
	fmt.Println("  2. Drag and drop the 'extension' folder into the page (or click Load unpacked).")
	fmt.Println("  3. Open open.spotify.com and click the Spoticow extension icon once.")

	if openFinder && runtime.GOOS == "darwin" {
		_ = exec.Command("/usr/bin/open", "-R", extDir).Run()
	}
	return nil
}

func socketPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".spoticow")
	if err = os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return "", errors.New("Directory ~/.spoticow must be private (0700).")
	}
	return filepath.Join(dir, "player.sock"), nil
}

// Chrome launches the same binary as a byte relay. Never write logs to stdout.
func Relay() error {
	path, err := socketPath()
	if err != nil {
		return err
	}
	return listenRelay(path, os.Stdin, os.Stdout, 3*time.Second)
}

func listenRelay(path string, browser io.Reader, output io.Writer, timeout time.Duration) error {
	lock, err := os.OpenFile(filepath.Join(filepath.Dir(path), "player.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("Could not acquire local relay lock: %w", err)
	}
	_ = os.Remove(path)
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return err
	}
	defer func() {
		l.Close()
		_ = os.Remove(path)
	}()
	return serveRelay(l, browser, output, timeout)
}

type relayReq struct {
	payload []byte
	reply   chan []byte
}

// The browser owns the relay socket so multiple local clients (such as TUI and
// SketchyBar) can query and control Spotify Web concurrently.
func serveRelay(l *net.UnixListener, browser io.Reader, output io.Writer, timeout time.Duration) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	replies := make(chan []byte)
	go func() {
		defer cancel()
		for {
			reply, err := readFrame(browser)
			if err != nil {
				return
			}
			select {
			case replies <- reply:
			case <-ctx.Done():
				return
			}
		}
	}()

	requests := make(chan relayReq)
	brokerErr := make(chan error, 1)
	go func() {
		defer cancel()
		brokerErr <- broker(ctx, requests, output, replies, timeout)
	}()

	stopAccept := context.AfterFunc(ctx, func() { l.Close() })
	defer stopAccept()

	var wg sync.WaitGroup
	for {
		c, err := l.AcceptUnix()
		if err != nil {
			break
		}
		wg.Add(1)
		go func(conn net.Conn) {
			defer wg.Done()
			defer conn.Close()
			stopConn := context.AfterFunc(ctx, func() { conn.Close() })
			defer stopConn()
			for {
				payload, err := readFrame(conn)
				if err != nil {
					return
				}
				replyCh := make(chan []byte, 1)
				select {
				case requests <- relayReq{payload: payload, reply: replyCh}:
				case <-ctx.Done():
					return
				}
				select {
				case resp := <-replyCh:
					if writeFrame(conn, resp) != nil {
						return
					}
				case <-ctx.Done():
					return
				}
			}
		}(c)
	}
	wg.Wait()
	return <-brokerErr
}

func broker(ctx context.Context, requests <-chan relayReq, output io.Writer, replies <-chan []byte, timeout time.Duration) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case req := <-requests:
			if err := writeFrame(output, req.payload); err != nil {
				return err
			}
			// Drain even if the client disconnects. On timeout retire the native
			// port so its untagged reply never reaches a later request.
			timer := time.NewTimer(timeout)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil
			case <-timer.C:
				return context.DeadlineExceeded
			case response := <-replies:
				timer.Stop()
				req.reply <- response
			}
		}
	}
}

type WebClient struct {
	path   string
	mu     sync.Mutex
	conn   net.Conn
	closed bool
}

func NewWebClient() (*WebClient, error) {
	path, err := socketPath()
	if err != nil {
		return nil, err
	}
	return &WebClient{path: path}, nil
}

func (w *WebClient) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	w.closed = true
	if w.conn != nil {
		w.conn.Close()
		w.conn = nil
	}
}

func (w *WebClient) connection(ctx context.Context) (net.Conn, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || ctx.Err() != nil {
		return nil, ErrWeb
	}
	if w.conn == nil {
		var d net.Dialer
		c, err := d.DialContext(ctx, "unix", w.path)
		if err != nil {
			return nil, ErrWeb
		}
		w.conn = c
	}
	return w.conn, nil
}

func (w *WebClient) Request(ctx context.Context, action string) (Playback, error) {
	c, err := w.connection(ctx)
	if err != nil || ctx.Err() != nil {
		return Playback{}, ErrWeb
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	out, err := exchange(c, action)
	if !stop() || err != nil {
		c.Close()
		w.mu.Lock()
		if w.conn == c {
			w.conn = nil
		}
		w.mu.Unlock()
		return Playback{}, ErrWeb
	}
	return Decode(out)
}

func exchange(c io.ReadWriter, action string) ([]byte, error) {
	b, err := json.Marshal(action)
	if err != nil {
		return nil, err
	}
	if err := writeFrame(c, b); err != nil {
		return nil, err
	}
	return readFrame(c)
}

func writeFrame(w io.Writer, data []byte) error {
	packet := make([]byte, 4, 4+len(data))
	binary.NativeEndian.PutUint32(packet, uint32(len(data)))
	_, err := w.Write(append(packet, data...))
	return err
}

func readFrame(c io.Reader) ([]byte, error) {
	var n uint32
	if err := binary.Read(c, binary.NativeEndian, &n); err != nil {
		return nil, err
	}
	if n == 0 || n > 16384 {
		return nil, errors.New("Invalid browser message size.")
	}
	out := make([]byte, n)
	_, err := io.ReadFull(c, out)
	return out, err
}
