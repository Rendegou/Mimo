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
	release := fmt.Sprintf(`{"tag_name":"v99.0.0","assets":[{"name":"Mimo.exe","size":%d,"digest":"sha256:%s"}]}`, len(data), digest)
	payload := data
	code := 200
	u := windowsUpdate{client: &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
		var body io.Reader
		switch r.URL.String() {
		case latestRelease:
			body = strings.NewReader(release)
		case "https://github.com/Rendegou/Mimo/releases/download/v99.0.0/Mimo.exe":
			body = bytes.NewReader(payload)
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: code, Body: io.NopCloser(body)}, nil
	})}}
	defer u.cleanup()
	ctx := context.Background()
	code = 404
	if state, err := u.check(ctx); err != nil || state != "empty" {
		t.Fatal(state, err)
	}
	code = 200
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
