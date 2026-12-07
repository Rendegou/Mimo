package main

import (
	"context"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

var version = "dev" // set by the tag build
const releasePage = "https://github.com/Rendegou/Mimo/releases"
const latestRelease = releasePage + "/latest"
const maxPackage = 128 << 20
const maxChecksumFile = 64 << 10

var stableTag = regexp.MustCompile(`^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
var integrityError = errors.New("invalid update package")

func newer(tag, current string) bool {
	if !stableTag.MatchString(tag) {
		return false
	}
	if current == "dev" {
		return true
	}
	base, pre, _ := strings.Cut(current, "-")
	if !stableTag.MatchString(base) {
		return false
	}
	a, b := strings.Split(tag[1:], "."), strings.Split(base[1:], ".")
	for i := range a {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return pre != ""
}

func releaseClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = releaseProxy()
	return &http.Client{Transport: transport, Timeout: 3 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 4 || req.URL.Scheme != "https" {
			return integrityError
		}
		switch req.URL.Host {
		case "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
			return nil
		}
		return integrityError
	}}
}

type updatePackage struct {
	Tag    string
	Size   int64
	digest string
}
type windowsUpdate struct {
	mu         sync.Mutex
	lifetime   context.Context
	client     *http.Client
	quit       func()
	pkg        updatePackage
	staged     string
	restarting bool
}

func (u *windowsUpdate) cleanup() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.discard()
}
func (u *windowsUpdate) discard() {
	if u.staged != "" {
		os.Remove(u.staged)
		u.staged = ""
	}
}
func releaseRequest(ctx context.Context, client *http.Client, method, target string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mimo/"+version)
	return client.Do(req)
}

func (u *windowsUpdate) latestTag(ctx context.Context) (string, error) {
	client := *u.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := releaseRequest(ctx, &client, http.MethodGet, latestRelease)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return "", nil
	}
	if resp.StatusCode != http.StatusFound {
		return "", fmt.Errorf("release status %d", resp.StatusCode)
	}
	base, _ := url.Parse(latestRelease)
	location, err := base.Parse(resp.Header.Get("Location"))
	if err != nil || location.Scheme != "https" || location.Host != "github.com" ||
		location.User != nil || location.RawQuery != "" || location.Fragment != "" {
		return "", integrityError
	}
	if location.EscapedPath() == "/Rendegou/Mimo/releases" {
		return "", nil
	}
	tag, ok := strings.CutPrefix(location.EscapedPath(), "/Rendegou/Mimo/releases/tag/")
	if !ok || !stableTag.MatchString(tag) {
		return "", integrityError
	}
	return tag, nil
}

func (u *windowsUpdate) check(ctx context.Context) (string, error) {
	tag, err := u.latestTag(ctx)
	if err != nil {
		return "", err
	}
	if tag == "" {
		return "empty", nil
	}
	if !newer(tag, version) {
		return "latest", nil
	}
	base := releasePage + "/download/" + tag + "/"
	digest, err := u.releaseChecksum(ctx, base+"SHA256SUMS.txt")
	if err != nil {
		return "", err
	}
	resp, err := releaseRequest(ctx, u.client, http.MethodHead, base+"Mimo.exe")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("asset metadata status %d", resp.StatusCode)
	}
	if resp.ContentLength <= 0 || resp.ContentLength > maxPackage {
		return "", integrityError
	}
	u.pkg = updatePackage{tag, resp.ContentLength, digest}
	return "available", nil
}

func (u *windowsUpdate) releaseChecksum(ctx context.Context, target string) (string, error) {
	resp, err := releaseRequest(ctx, u.client, http.MethodGet, target)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksum status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxChecksumFile+1))
	if err != nil {
		return "", err
	}
	if len(body) > maxChecksumFile {
		return "", integrityError
	}
	digest := ""
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || strings.TrimPrefix(fields[1], "*") != "Mimo.exe" {
			continue
		}
		raw, err := hex.DecodeString(fields[0])
		if err != nil || len(raw) != sha256.Size || len(fields) != 2 || digest != "" {
			return "", integrityError
		}
		digest = hex.EncodeToString(raw)
	}
	if digest == "" {
		return "", integrityError
	}
	return digest, nil
}

// Both the repository and the asset name are fixed. Never accept a path,
// executable URL or checksum from the WebView.
func (u *windowsUpdate) download(ctx context.Context, exe string) error {
	resp, err := releaseRequest(ctx, u.client, http.MethodGet, releasePage+"/download/"+u.pkg.Tag+"/Mimo.exe")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("asset status %d", resp.StatusCode)
	}
	f, err := os.CreateTemp(filepath.Dir(exe), ".mimo-update-*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if u.staged != f.Name() {
			os.Remove(f.Name())
		}
	}()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, u.pkg.Size+1))
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if n != u.pkg.Size || hex.EncodeToString(hash.Sum(nil)) != u.pkg.digest {
		return integrityError
	}
	image, err := pe.Open(f.Name())
	if err != nil {
		return integrityError
	}
	defer image.Close()
	if image.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || image.Characteristics&pe.IMAGE_FILE_DLL != 0 {
		return integrityError
	}
	u.staged = f.Name()
	return nil
}

func (u *windowsUpdate) install(exe string, start func(string) error) error {
	// Rename first, then recheck the actual file to be launched. Restore the
	// previous executable if replacement, verification or process creation fails.
	backup := u.staged + ".bak"
	if err := os.Rename(exe, backup); err != nil {
		return err
	}
	if err := os.Rename(u.staged, exe); err != nil {
		return errors.Join(err, os.Rename(backup, exe))
	}
	u.staged = ""
	f, err := os.Open(exe)
	if err == nil {
		hash := sha256.New()
		var n int64
		n, err = io.Copy(hash, io.LimitReader(f, u.pkg.Size+1))
		f.Close()
		if err == nil && (n != u.pkg.Size || hex.EncodeToString(hash.Sum(nil)) != u.pkg.digest) {
			err = integrityError
		}
	}
	if err == nil {
		err = start(exe)
	}
	if err != nil {
		return errors.Join(err, os.Rename(backup, exe))
	}
	// Windows can keep the old image mapped until this process exits.
	// Keep the previous version in the same directory for manual recovery.
	return nil
}

func restartUpdated(exe string) error {
	cmd := exec.Command(exe, "-wait-for-update", strconv.Itoa(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}
func waitForUpdate(pid uint32) error {
	if pid != uint32(os.Getppid()) {
		return nil
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return nil
	}
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	status, err := windows.WaitForSingleObject(h, 30000)
	if err != nil {
		return err
	}
	if status != windows.WAIT_OBJECT_0 {
		return errors.New("previous Mimo did not exit")
	}
	return nil
}
func (u *windowsUpdate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if !u.mu.TryLock() {
		w.WriteHeader(409)
		return
	}
	defer u.mu.Unlock()
	if u.restarting {
		w.WriteHeader(409)
		return
	}
	action := r.Header.Get("X-Mimo-Update")
	if r.Method != "POST" || action == "" {
		w.WriteHeader(400)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		w.WriteHeader(500)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	if u.lifetime != nil {
		unsubscribe := context.AfterFunc(u.lifetime, cancel)
		defer unsubscribe()
	}
	state := "idle"
	switch action {
	case "status":
	case "check":
		u.discard()
		u.pkg = updatePackage{}
		ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		state, err = u.check(ctx)
	case "download":
		if u.pkg.Tag == "" || u.staged != "" {
			w.WriteHeader(409)
			return
		}
		err = u.download(ctx, exe)
	case "cancel":
		u.discard()
		u.pkg = updatePackage{}
	case "restart":
		if u.staged == "" || r.Header.Get("X-Mimo-Confirm") != u.pkg.Tag {
			w.WriteHeader(409)
			return
		}
		err = u.install(exe, restartUpdated)
		if err == nil {
			u.restarting = true
			state = "restarting"
		}
	default:
		w.WriteHeader(400)
		return
	}
	if err != nil {
		state = "failed"
		if errors.Is(err, integrityError) {
			state = "invalid"
			u.discard()
			u.pkg = updatePackage{}
		}
	} else if !u.restarting {
		if u.staged != "" {
			state = "ready"
		} else if u.pkg.Tag != "" {
			state = "available"
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"state": state, "version": version, "tag": u.pkg.Tag, "size": u.pkg.Size, "ready": u.staged != ""})
	if u.restarting {
		u.quit()
	}
}
