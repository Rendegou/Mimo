package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

type updateTransport func(*http.Request) (*http.Response, error)

func (f updateTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUpdateVersions(t *testing.T) {
	for _, tc := range []struct {
		tag, from string
		want      bool
	}{
		{"v1.10.0", "v1.9.9", true}, {"v1.2.0", "v1.2.0", false}, {"v0.1.0", "dev", true},
		{"v0.1.0", "v1.0.0", false}, {"v1.0.0", "v1.0.0-beta.1", true}, {"../Mimo", "dev", false}, {"v1.2.3-beta", "dev", false},
	} {
		if newer(tc.tag, tc.from) != tc.want {
			t.Fatal(tc)
		}
	}
}

func TestUpdateVerification(t *testing.T) {
	exe, _ := os.Executable()
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "Mimo.exe")
	if err = os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	checksums := strings.ToUpper(digest) + "  Mimo.exe\r\n" + digest + "  Mimo-linux-amd64.tar.gz\r\n"
	payload := data
	latestStatus := http.StatusFound
	u := windowsUpdate{client: &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
		response := &http.Response{StatusCode: 200, Header: make(http.Header), Body: http.NoBody}
		switch r.URL.String() {
		case latestRelease:
			response.StatusCode = latestStatus
			response.Header.Set("Location", releasePage+"/tag/v99.0.0")
		case releasePage + "/download/v99.0.0/SHA256SUMS.txt":
			response.Body = io.NopCloser(strings.NewReader(checksums))
		case releasePage + "/download/v99.0.0/Mimo.exe":
			if r.Method == http.MethodHead {
				response.ContentLength = int64(len(data))
			} else {
				response.Body = io.NopCloser(bytes.NewReader(payload))
			}
		default:
			t.Fatal(r.URL)
		}
		return response, nil
	})}}
	defer u.cleanup()
	ctx := context.Background()
	latestStatus = http.StatusNotFound
	if state, err := u.check(ctx); err != nil || state != "empty" {
		t.Fatal(state, err)
	}
	latestStatus = http.StatusFound
	if state, err := u.check(ctx); err != nil || state != "available" {
		t.Fatal(state, err)
	}
	payload = bytes.Repeat([]byte("x"), len(data))
	if err := u.download(ctx, target); !errors.Is(err, integrityError) || u.staged != "" {
		t.Fatal(err)
	}
	payload = data
	for _, tamper := range []bool{true, false} {
		if err := u.download(ctx, target); err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest("POST", "/api/update", nil)
		r.Header.Set("X-Mimo-Update", "restart")
		w := httptest.NewRecorder()
		u.ServeHTTP(w, r)
		if w.Code != 409 {
			t.Fatal("restart without confirmation")
		}
		if tamper {
			if err := os.WriteFile(u.staged, []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		called := false
		err := u.install(target, func(string) error { called = true; return errors.New("simulated launch failure") })
		old, readErr := os.ReadFile(target)
		if err == nil || readErr != nil || called == tamper || string(old) != "original" {
			t.Fatal(err, readErr, called)
		}
	}
}

func TestUpdateLatestRedirect(t *testing.T) {
	for _, tc := range []struct {
		location, want string
		invalid        bool
	}{
		{"/Rendegou/Mimo/releases/tag/v0.2.1", "v0.2.1", false},
		{releasePage, "", false},
		{"", "", true},
		{"http://github.com/Rendegou/Mimo/releases/tag/v0.2.1", "", true},
		{"https://github.com.example.org/Rendegou/Mimo/releases/tag/v0.2.1", "", true},
		{"/another/Mimo/releases/tag/v0.2.1", "", true},
		{releasePage + "/tag/v0.2.1-beta", "", true},
		{releasePage + "/tag/v0.2.1%2Fother", "", true},
	} {
		t.Run(tc.location, func(t *testing.T) {
			client := releaseClient()
			client.Transport = updateTransport(func(r *http.Request) (*http.Response, error) {
				if r.Method != http.MethodGet || r.URL.String() != latestRelease {
					t.Fatalf("unexpected request %s %s", r.Method, r.URL)
				}
				header := make(http.Header)
				header.Set("Location", tc.location)
				return &http.Response{StatusCode: http.StatusFound, Header: header, Body: http.NoBody}, nil
			})
			got, err := (&windowsUpdate{client: client}).latestTag(context.Background())
			if got != tc.want || errors.Is(err, integrityError) != tc.invalid || !tc.invalid && err != nil {
				t.Fatalf("tag %q, error %v", got, err)
			}
		})
	}
}

func TestUpdateChecksumManifestRejectsInvalidMetadata(t *testing.T) {
	digest := strings.Repeat("a", sha256.Size*2)
	for _, body := range []string{
		"deadbeef  Mimo.exe\n",
		digest + "  Mimo-linux.zip\n",
		digest + " *Mimo.exe\n" + digest + "  Mimo.exe\n",
		digest + "  Mimo.exe\n" + strings.Repeat(" ", maxChecksumFile),
	} {
		u := windowsUpdate{client: &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}}
		if _, err := u.releaseChecksum(context.Background(), releasePage+"/download/v1.0.0/SHA256SUMS.txt"); !errors.Is(err, integrityError) {
			t.Fatalf("unexpected error %v", err)
		}
	}
}

func TestUpdateLiveRelease(t *testing.T) {
	if os.Getenv("MIMO_TEST_LIVE_UPDATE") != "1" {
		t.Skip("requires access to the public release assets")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	u := windowsUpdate{client: releaseClient()}
	defer u.cleanup()
	state, err := u.check(ctx)
	if err != nil || state != "available" {
		t.Fatalf("check: %q %v", state, err)
	}
	if err := u.download(ctx, filepath.Join(t.TempDir(), "Mimo.exe")); err != nil {
		t.Fatal(err)
	}
	t.Logf("downloaded and verified %s (%d bytes)", u.pkg.Tag, u.pkg.Size)
}

// Run the swap against an actual mapped Windows image in a private directory.
// A test binary under the normal go test path is never replaced.
func TestUpdateHandoff(t *testing.T) {
	dir := os.Getenv("MIMO_TEST_HANDOFF")
	if dir == "" {
		dir = t.TempDir()
		self, _ := os.Executable()
		data, err := os.ReadFile(self)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"Mimo.exe", "new.tmp"} {
			if err = os.WriteFile(filepath.Join(dir, name), data, 0700); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.Command(filepath.Join(dir, "Mimo.exe"), "-test.run=^TestUpdateHandoff$")
		cmd.Env = append(os.Environ(), "MIMO_TEST_HANDOFF="+dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		for i := 0; i < 100; i++ {
			if _, err := os.Stat(filepath.Join(dir, "started")); err == nil {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("new process did not resume")
	}
	self, _ := os.Executable()
	if !strings.EqualFold(self, filepath.Join(dir, "Mimo.exe")) {
		t.Fatal("unexpected test executable")
	}
	if *previousPID != 0 {
		if err := waitForUpdate(uint32(*previousPID)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "started"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	staged := filepath.Join(dir, "new.tmp")
	data, err := os.ReadFile(staged)
	if err != nil {
		t.Fatal(err)
	}
	u := windowsUpdate{staged: staged, pkg: updatePackage{Size: int64(len(data)), digest: fmt.Sprintf("%x", sha256.Sum256(data))}}
	if err := u.install(self, func(path string) error {
		cmd := exec.Command(path, "-test.run=^TestUpdateHandoff$", "-wait-for-update", strconv.Itoa(os.Getpid()))
		return cmd.Start()
	}); err != nil {
		t.Fatal(err)
	}
}
