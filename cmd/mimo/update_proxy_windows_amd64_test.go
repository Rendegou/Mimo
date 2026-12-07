package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWindowsUpdateProxySelection(t *testing.T) {
	for _, tt := range []struct {
		target, server, bypass, want string
	}{
		{latestRelease, "127.0.0.1:7890", "", "http://127.0.0.1:7890"},
		{latestRelease, "http=127.0.0.1:8080;https=127.0.0.1:7890", "<local>", "http://127.0.0.1:7890"},
		{latestRelease, "http=127.0.0.1:8080", "", ""},
		{latestRelease, "127.0.0.1:7890", "GitHub.COM:443", ""},
		{"https://release-assets.githubusercontent.com/file", "127.0.0.1:7890", "*.githubusercontent.com", ""},
		{"https://release-assets.githubusercontent.com/file", "127.0.0.1:7890", "github.com", "http://127.0.0.1:7890"},
		{"https://intranet/file", "127.0.0.1:7890", "<local>", ""},
		{latestRelease, "", "", ""},
	} {
		target, err := url.Parse(tt.target)
		if err != nil {
			t.Fatal(err)
		}
		proxy, err := selectWindowsProxy(target, tt.server, tt.bypass)
		got := ""
		if proxy != nil {
			got = proxy.String()
		}
		if err != nil || got != tt.want {
			t.Fatalf("%s via %q, bypass %q: got %q, %v, want %q", tt.target, tt.server, tt.bypass, got, err, tt.want)
		}
	}
}

func TestReleaseClientUsesProxyForGithubHTTPS(t *testing.T) {
	hosts := make(chan string, 2)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect {
			hosts <- r.Host
		}
		http.Error(w, "test proxy reached", http.StatusBadGateway)
	}))
	defer proxy.Close()
	t.Setenv("HTTPS_PROXY", "")
	client := releaseClient()
	transport := client.Transport.(*http.Transport)
	defer transport.CloseIdleConnections()
	transport.Proxy = proxyForUpdate(func(r *http.Request) (*url.URL, error) {
		return selectWindowsProxy(r.URL, proxy.Listener.Addr().String(), "")
	})
	for _, target := range []string{latestRelease, "https://release-assets.githubusercontent.com/file"} {
		_, err := client.Get(target)
		if err == nil || !strings.Contains(err.Error(), "Bad Gateway") {
			t.Fatalf("proxy not contacted for %s: %v", target, err)
		}
		u, _ := url.Parse(target)
		select {
		case host := <-hosts:
			if host != u.Host+":443" {
				t.Fatalf("CONNECT host %q, want %q", host, u.Host+":443")
			}
		default:
			t.Fatalf("CONNECT missing for %s", target)
		}
	}
}

func TestWindowsProxyNativePAC(t *testing.T) {
	if os.Getenv("MIMO_TEST_NATIVE_PROXY") != "1" {
		t.Skip("requires Windows WinHTTP access to a local PAC server")
	}
	script := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig")
		fmt.Fprint(w, `function FindProxyForURL(url, host) {
			return host === "github.com" ? "PROXY 127.0.0.1:7890" : "DIRECT";
		}`)
	}))
	defer script.Close()
	for _, tt := range []struct{ target, want string }{
		{latestRelease, "http://127.0.0.1:7890"},
		{"https://release-assets.githubusercontent.com/file", ""},
	} {
		r := httptest.NewRequest(http.MethodGet, tt.target, nil)
		got, err := automaticUpdateProxy(r, script.URL+"/proxy.pac", 5*time.Second)
		if err != nil || got == nil && tt.want != "" || got != nil && got.String() != tt.want {
			t.Fatalf("%s: got %v, %v, want %q", tt.target, got, err, tt.want)
		}
	}
}
