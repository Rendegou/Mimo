package monitor

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// The elevated process only collects ETW. No UI, configuration, MCP or
// command execution. A disconnected or stalled client releases ETW.
type NetworkRelay struct {
	conn    net.Conn
	decoder *json.Decoder
}

func (r *NetworkRelay) Close() { r.conn.Close() }

type trafficBatch struct {
	Valid bool
	Rows  map[uint32][3]uint64
}

func (r *NetworkRelay) drain(dst map[uint32]traffic) (bool, error) {
	r.conn.SetDeadline(time.Now().Add(120 * time.Millisecond))
	if _, err := r.conn.Write([]byte{1}); err != nil {
		return false, err
	}
	var b trafficBatch
	if err := r.decoder.Decode(&b); err != nil {
		return false, err
	}
	clear(dst)
	for pid, v := range b.Rows {
		dst[pid] = traffic{rx: v[0], tx: v[1], first: v[2]}
	}
	return b.Valid, nil
}

func RequestNetworkRelay() (*NetworkRelay, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return nil, err
	}
	defer listener.Close()
	var secret [32]byte
	rand.Read(secret[:])
	key := hex.EncodeToString(secret[:])
	args, _ := windows.UTF16PtrFromString("-network-helper=" + strconv.Itoa(listener.Addr().(*net.TCPAddr).Port) + ":" + key)
	path, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return nil, err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	if err = windows.ShellExecute(0, verb, path, args, nil, windows.SW_HIDE); err != nil {
		return nil, err
	}
	listener.SetDeadline(time.Now().Add(8 * time.Second))
	c, err := listener.AcceptTCP()
	if err != nil {
		return nil, err
	}
	c.SetDeadline(time.Now().Add(4 * time.Second))
	var proof [64]byte
	if _, err = io.ReadFull(c, proof[:]); err != nil || subtle.ConstantTimeCompare(proof[:], []byte(key)) != 1 {
		c.Close()
		return nil, errors.New("network helper handshake failed")
	}
	if _, err = c.Write([]byte{1}); err != nil {
		c.Close()
		return nil, err
	}
	var ok [1]byte
	if _, err = io.ReadFull(c, ok[:]); err != nil || ok[0] != 1 {
		c.Close()
		return nil, errors.New("ETW unavailable")
	}
	return &NetworkRelay{conn: c, decoder: json.NewDecoder(c)}, nil
}

func RunNetworkHelper(arg string) {
	port, key, ok := strings.Cut(arg, ":")
	n, err := strconv.ParseUint(port, 10, 16)
	if !ok || err != nil || n < 1024 || len(key) != 64 {
		return
	}
	if _, err = hex.DecodeString(key); err != nil {
		return
	}
	c, err := net.DialTimeout("tcp4", "127.0.0.1:"+port, 3*time.Second)
	if err != nil {
		return
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(8 * time.Second))
	if _, err = io.WriteString(c, key); err != nil {
		return
	}
	var tick [1]byte
	if _, err = io.ReadFull(c, tick[:]); err != nil || tick[0] != 1 {
		return
	}
	var trace networkTrace
	if trace.start() != nil {
		return
	}
	defer trace.stop()
	if _, err = c.Write([]byte{1}); err != nil {
		return
	}
	serveTraffic(c, &trace)
}
func serveTraffic(c net.Conn, trace *networkTrace) {
	enc := json.NewEncoder(c)
	data := map[uint32]traffic{}
	b := trafficBatch{Rows: map[uint32][3]uint64{}}
	for {
		c.SetDeadline(time.Now().Add(8 * time.Second))
		var tick [1]byte
		if _, err := io.ReadFull(c, tick[:]); err != nil || tick[0] != 1 {
			return
		}
		select {
		case <-trace.done:
			return
		default:
		}
		b.Valid = trace.drain(data)
		clear(b.Rows)
		for pid, v := range data {
			b.Rows[pid] = [3]uint64{v.rx, v.tx, v.first}
		}
		if enc.Encode(b) != nil {
			return
		}
	}
}
func (r *ResourceSampler) AttachRelay(relay *NetworkRelay) bool {
	d := &r.detail
	if d.netFailure != "denied" || d.relay != nil || !time.Now().Before(d.netUntil) {
		return false
	}
	d.relay = relay
	d.netFailure = ""
	d.lastNet = time.Now()
	d.traffic = make(map[uint32]traffic)
	return true
}
