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
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

// The elevated process only collects and aggregates ETW traffic.
type NetworkRelay struct {
	conn    net.Conn
	decoder *json.Decoder
	paused  bool
}

func (r *NetworkRelay) Close() { r.conn.Close() }

type trafficBatch struct {
	Valid bool
	State string `json:",omitempty"`
	Rows  map[uint32][3]uint64
}

const (
	trafficPoll      byte = 1
	trafficPause     byte = 2
	trafficIOTimeout      = 120 * time.Millisecond
	trafficLease          = 8 * time.Second
)

func (r *NetworkRelay) pause() error {
	if r.paused {
		return nil
	}
	r.conn.SetWriteDeadline(time.Now().Add(trafficIOTimeout))
	_, err := r.conn.Write([]byte{trafficPause})
	if err == nil {
		r.paused = true
	}
	return err
}

func (r *NetworkRelay) drain(dst map[uint32]traffic) (bool, string, error) {
	r.conn.SetDeadline(time.Now().Add(trafficIOTimeout))
	if _, err := r.conn.Write([]byte{trafficPoll}); err != nil {
		return false, "", err
	}
	r.paused = false
	var b trafficBatch
	if err := r.decoder.Decode(&b); err != nil {
		return false, "", err
	}
	clear(dst)
	for pid, v := range b.Rows {
		dst[pid] = traffic{rx: v[0], tx: v[1], first: v[2]}
	}
	return b.Valid, b.State, nil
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
	if _, err = c.Write([]byte{1}); err != nil {
		trace.stop()
		return
	}
	serveTraffic(c, &trace, trafficLease)
}

type relayTrace interface {
	start() error
	stop()
	running() bool
	drain(map[uint32]traffic) bool
}

func serveTraffic(c net.Conn, trace relayTrace, lease time.Duration) {
	// ETW can take longer to start or stop than the sampler's I/O budget.
	// Keep the protocol responsive while one worker owns those transitions.
	var traceMu sync.Mutex
	var wanted, pausePending atomic.Bool
	wanted.Store(true)
	changed := make(chan struct{}, 1)
	stop, done := make(chan struct{}), make(chan struct{})
	warming, unavailable := true, false
	go func() {
		defer close(done)
		defer trace.stop()
		for {
			select {
			case <-stop:
				return
			case <-changed:
				traceMu.Lock()
				if pausePending.Swap(false) {
					trace.stop()
					unavailable = false
				}
				if wanted.Load() && !trace.running() {
					trace.stop()
					unavailable = trace.start() != nil
					warming = true
				}
				traceMu.Unlock()
			}
		}
	}()
	defer func() {
		close(stop)
		<-done
	}()
	setDemand := func(active bool) {
		wanted.Store(active)
		if !active {
			pausePending.Store(true)
		}
		select {
		case changed <- struct{}{}:
		default:
		}
	}

	enc := json.NewEncoder(c)
	data := map[uint32]traffic{}
	b := trafficBatch{Rows: map[uint32][3]uint64{}}
	active := true
	for {
		var readDeadline time.Time
		if active {
			readDeadline = time.Now().Add(lease)
		}
		c.SetReadDeadline(readDeadline)
		var tick [1]byte
		if _, err := io.ReadFull(c, tick[:]); err != nil {
			if active && errors.Is(err, os.ErrDeadlineExceeded) {
				active = false
				setDemand(false)
				continue
			}
			return
		}
		switch tick[0] {
		case trafficPause:
			active = false
			setDemand(false)
			continue
		case trafficPoll:
		default:
			return
		}
		clear(b.Rows)
		b.Valid, b.State = false, "warming"
		if !active {
			active = true
			setDemand(true)
		} else if !pausePending.Load() && traceMu.TryLock() {
			if trace.running() {
				valid := trace.drain(data)
				if !warming {
					b.Valid, b.State = valid, ""
					for pid, v := range data {
						b.Rows[pid] = [3]uint64{v.rx, v.tx, v.first}
					}
				}
				warming = false
			} else {
				if unavailable {
					b.State = "unavailable"
				}
				setDemand(true)
			}
			traceMu.Unlock()
		}
		c.SetWriteDeadline(time.Now().Add(lease))
		if enc.Encode(b) != nil {
			return
		}
	}
}

// CanAuthorizeNetwork reports whether current network demand needs elevation.
func (r *ResourceSampler) CanAuthorizeNetwork() bool {
	d := &r.detail
	return d.relay == nil && d.netFailure == "denied" && time.Now().Before(d.netUntil)
}

func (r *ResourceSampler) AttachRelay(relay *NetworkRelay) bool {
	d := &r.detail
	if relay == nil || d.relay != nil {
		return false
	}
	d.trace.stop()
	d.relay = relay
	d.netFailure = ""
	d.lastNet = time.Time{}
	d.traffic = make(map[uint32]traffic)
	return true
}
