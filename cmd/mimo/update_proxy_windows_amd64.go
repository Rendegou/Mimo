package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winHTTP                 = windows.NewLazySystemDLL("winhttp.dll")
	getWindowsProxyConfig   = winHTTP.NewProc("WinHttpGetIEProxyConfigForCurrentUser")
	openProxySession        = winHTTP.NewProc("WinHttpOpen")
	closeProxySession       = winHTTP.NewProc("WinHttpCloseHandle")
	resolveWindowsAutoProxy = winHTTP.NewProc("WinHttpGetProxyForUrl")
	freeWindowsProxyString  = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalFree")
)

type windowsProxyConfig struct {
	autoDetect     uint32
	script, server *uint16
	bypass         *uint16
}

func releaseProxy() func(*http.Request) (*url.URL, error) {
	return proxyForUpdate(readWindowsProxy)
}

func proxyForUpdate(systemProxy func(*http.Request) (*url.URL, error)) func(*http.Request) (*url.URL, error) {
	return func(r *http.Request) (*url.URL, error) {
		// Preserve explicitly configured environment proxies and their NO_PROXY rules.
		for _, key := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
			if value := os.Getenv(key); value != "" && strings.EqualFold(key, r.URL.Scheme+"_proxy") {
				return http.ProxyFromEnvironment(r)
			}
		}
		return systemProxy(r)
	}
}

func readWindowsProxy(r *http.Request) (*url.URL, error) {
	var config windowsProxyConfig
	ok, _, _ := getWindowsProxyConfig.Call(uintptr(unsafe.Pointer(&config)))
	defer freeProxyStrings(config.script, config.server, config.bypass)
	if ok == 0 {
		return nil, nil
	}
	server := windows.UTF16PtrToString(config.server)
	script := windows.UTF16PtrToString(config.script)
	if script != "" {
		proxy, err := automaticUpdateProxy(r, script, 5*time.Second)
		if err == nil || server == "" || r.Context().Err() != nil {
			return proxy, err
		}
	}
	if server != "" {
		return selectWindowsProxy(r.URL, server, windows.UTF16PtrToString(config.bypass))
	}
	if config.autoDetect == 0 {
		return nil, nil
	}
	proxy, err := automaticUpdateProxy(r, "", 2*time.Second)
	if err != nil && r.Context().Err() == nil {
		return nil, nil // No usable WPAD configuration. Try the normal direct route.
	}
	return proxy, err
}

// WinHTTP may block while finding a proxy script. Bound concurrent discovery
// and let canceled update requests return while WinHTTP completes.
var updateProxyDiscovery = make(chan struct{}, 1)

func automaticUpdateProxy(r *http.Request, script string, timeout time.Duration) (*url.URL, error) {
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	select {
	case updateProxyDiscovery <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	type discovery struct {
		server string
		err    error
	}
	result := make(chan discovery, 1)
	go func() {
		defer func() { <-updateProxyDiscovery }()
		server, err := discoverProxy(r.URL.String(), script)
		result <- discovery{server, err}
	}()
	select {
	case found := <-result:
		if found.err != nil {
			return nil, found.err
		}
		return selectWindowsProxy(r.URL, found.server, "")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func discoverProxy(target, script string) (string, error) {
	const (
		noProxy          = 1
		namedProxy       = 3
		autoDetectFlag   = 1
		configURLFlag    = 2
		dhcpAndDNSDetect = 3
	)
	session, _, callErr := openProxySession.Call(0, noProxy, 0, 0, 0)
	if session == 0 {
		return "", fmt.Errorf("open Windows proxy session: %w", callErr)
	}
	defer closeProxySession.Call(session)

	var options struct {
		flags, detect uint32
		script        *uint16
		reserved      uintptr
		reservedFlag  uint32
		autoLogin     uint32
	}
	if script != "" {
		options.flags = configURLFlag
		options.script, _ = windows.UTF16PtrFromString(script)
	} else {
		options.flags = autoDetectFlag
		options.detect = dhcpAndDNSDetect
	}
	var info struct {
		access         uint32
		server, bypass *uint16
	}
	wideTarget, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return "", err
	}
	ok, _, callErr := resolveWindowsAutoProxy.Call(session, uintptr(unsafe.Pointer(wideTarget)),
		uintptr(unsafe.Pointer(&options)), uintptr(unsafe.Pointer(&info)))
	defer freeProxyStrings(info.server, info.bypass)
	if ok == 0 {
		return "", fmt.Errorf("resolve Windows proxy: %w", callErr)
	}
	if info.access != namedProxy {
		return "", nil
	}
	return windows.UTF16PtrToString(info.server), nil
}

func freeProxyStrings(values ...*uint16) {
	for _, value := range values {
		if value != nil {
			freeWindowsProxyString.Call(uintptr(unsafe.Pointer(value)))
		}
	}
}

func selectWindowsProxy(target *url.URL, server, bypass string) (*url.URL, error) {
	host := strings.ToLower(target.Hostname())
	port := target.Port()
	if port == "" {
		port = "80"
		if target.Scheme == "https" {
			port = "443"
		}
	}
	for _, rule := range strings.FieldsFunc(strings.ToLower(bypass), proxySeparator) {
		if rule == "<local>" && !strings.ContainsAny(host, ".:") {
			return nil, nil
		}
		if rule == host || rule == host+":"+port {
			return nil, nil
		}
		nameMatch, _ := path.Match(rule, host)
		portMatch, _ := path.Match(rule, host+":"+port)
		if nameMatch || portMatch {
			return nil, nil
		}
	}
	address := ""
	for _, entry := range strings.FieldsFunc(server, proxySeparator) {
		if protocol, addr, ok := strings.Cut(entry, "="); ok {
			if strings.EqualFold(protocol, target.Scheme) {
				address = addr
				break
			}
		} else if address == "" {
			address = entry
		}
	}
	if address == "" {
		return nil, nil
	}
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	proxy, err := url.Parse(address)
	if err != nil || proxy.Hostname() == "" || proxy.Path != "" || proxy.RawQuery != "" || proxy.Fragment != "" {
		return nil, fmt.Errorf("invalid Windows proxy address")
	}
	switch proxy.Scheme {
	case "http", "https", "socks5", "socks5h":
		return proxy, nil
	default:
		return nil, fmt.Errorf("unsupported Windows proxy scheme")
	}
}

func proxySeparator(r rune) bool {
	return r == ';' || r == ' ' || r == '\t'
}
