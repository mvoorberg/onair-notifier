//go:build linux

package detect

// Linux, two sources:
//
//   - PipeWire (the default sound server on current Ubuntu, Fedora and most
//     others). Every microphone is an Audio/Source node and every camera
//     PipeWire handles is a Video/Source node; a node's state is "running"
//     while something captures from it. `pw-dump --monitor` streams every
//     change as JSON. Apps capturing audio are Stream/Input/Audio nodes, which
//     name the app (shown locally only).
//   - /dev/video*: browsers and many call apps open cameras directly (V4L2),
//     bypassing PipeWire. inotify reports every open and close of those device
//     files, and /proc says which processes still hold one open.
//
// Nothing is opened for reading, recorded or sent: only "in use or not".

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

var (
	events = make(chan Event, 256)

	mu      sync.Mutex
	started bool
	// PipeWire nodes from the monitor, by node ID.
	nodes = map[int]pwNode{}
	// The listener's last report per device key. The poll compares against
	// this but never changes it, so a change only the poll sees is MISSED.
	reported = map[string]Event{}
	// Whether pw-dump is available (microphones and the apps list need it).
	havePipeWire bool
)

type pwNode struct {
	ID    int
	Class string // media.class
	Name  string
	State string // "running" while in use
	// Capture streams only.
	App         string
	PID         int
	CaptureSink bool // records a speaker's output (e.g. a visualiser), not a mic
}

// device is the node as a microphone or camera, if it is one.
func (n pwNode) device() (Event, bool) {
	var k Kind
	switch n.Class {
	case "Audio/Source", "Audio/Source/Virtual":
		k = Mic
	case "Video/Source":
		k = Camera
	default:
		return Event{}, false
	}
	return Event{Kind: k, ID: uint32(n.ID), Name: n.Name, InUse: n.State == "running"}, true
}

// pwObject is the part of a pw-dump object this needs. Info is null when the
// object was removed.
type pwObject struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
	Info *struct {
		State string                     `json:"state"`
		Props map[string]json.RawMessage `json:"props"`
	} `json:"info"`
}

func (o pwObject) node() (pwNode, bool) {
	if o.Info == nil || !strings.HasSuffix(o.Type, ":Node") {
		return pwNode{}, false
	}
	str := func(key string) string {
		raw, ok := o.Info.Props[key]
		if !ok {
			return ""
		}
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
		return string(raw) // a number or a bool
	}
	n := pwNode{ID: o.ID, Class: str("media.class"), State: o.Info.State}
	for _, k := range []string{"node.description", "node.nick", "node.name"} {
		if n.Name = str(k); n.Name != "" {
			break
		}
	}
	n.App = str("application.process.binary")
	if n.App == "" {
		n.App = str("application.name")
	}
	n.PID, _ = strconv.Atoi(str("application.process.id"))
	n.CaptureSink = str("stream.capture.sink") == "true"
	return n, true
}

// Start begins watching. Events arrive on the returned channel: an Initial
// event for every microphone and camera, then every change.
func Start() (<-chan Event, error) {
	mu.Lock()
	if started {
		mu.Unlock()
		return events, nil
	}
	started = true
	mu.Unlock()

	var problems []string

	// PipeWire: the monitor's first batch is the full current state.
	firstBatch := make(chan struct{})
	if _, err := exec.LookPath("pw-dump"); err != nil {
		problems = append(problems, "pw-dump not found, so microphones can't be watched (PipeWire is needed)")
		close(firstBatch)
	} else {
		havePipeWire = true
		go monitorPipeWire(firstBatch)
	}
	select {
	case <-firstBatch:
	case <-time.After(5 * time.Second):
		problems = append(problems, "pw-dump sent nothing within 5 s")
	}

	// Cameras opened directly.
	mu.Lock()
	for _, e := range scanVideo() {
		reported[e.Key()] = e
		e.Source = Initial
		send(e)
	}
	mu.Unlock()
	if err := watchVideo(); err != nil {
		problems = append(problems, "can't watch /dev/video* ("+err.Error()+"); the poll still checks cameras")
	}

	if len(problems) > 0 {
		return events, errors.New(strings.Join(problems, "; "))
	}
	return events, nil
}

// monitorPipeWire runs `pw-dump --monitor` and applies each batch of changes.
// If pw-dump exits (say PipeWire restarted), it starts it again.
func monitorPipeWire(firstBatch chan struct{}) {
	var once sync.Once
	done := func() { once.Do(func() { close(firstBatch) }) }
	for {
		cmd := exec.Command("pw-dump", "--monitor", "--no-colors")
		cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM} // ends with us
		out, err := cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err != nil {
			done()
			time.Sleep(5 * time.Second)
			continue
		}
		dec := json.NewDecoder(bufio.NewReader(out))
		first := true
		for {
			var batch []pwObject
			if dec.Decode(&batch) != nil {
				_ = cmd.Process.Kill()
				break
			}
			applyBatch(batch, first)
			if first {
				first = false
				done()
			}
		}
		_ = cmd.Wait()
		done()
		time.Sleep(2 * time.Second)
	}
}

func applyBatch(batch []pwObject, initial bool) {
	mu.Lock()
	defer mu.Unlock()
	source := Listener
	if initial {
		source = Initial
	}
	for _, o := range batch {
		if o.Info == nil { // removed
			old, ok := nodes[o.ID]
			delete(nodes, o.ID)
			if e, isDev := old.device(); ok && isDev {
				delete(reported, e.Key())
				e.Source, e.InUse = Removed, false
				send(e)
			}
			continue
		}
		n, ok := o.node()
		if !ok {
			continue
		}
		nodes[o.ID] = n
		e, isDev := n.device()
		if !isDev {
			continue
		}
		if prev, seen := reported[e.Key()]; seen && prev.InUse == e.InUse {
			continue
		}
		reported[e.Key()] = e
		e.Source = source
		send(e)
	}
}

// Recheck re-reads everything (the backstop poll), sending a Poll event for
// every device.
func Recheck() {
	var fresh []pwNode
	if havePipeWire {
		fresh = pipeWireSnapshot()
	}
	video := scanVideo()
	mu.Lock()
	defer mu.Unlock()
	for _, n := range fresh {
		if e, ok := n.device(); ok {
			e.Source = Poll
			send(e)
		}
	}
	for _, e := range video {
		e.Source = Poll
		send(e)
	}
}

// pipeWireSnapshot is a one-off pw-dump, for the poll.
func pipeWireSnapshot() []pwNode {
	out, err := exec.Command("pw-dump", "--no-colors").Output()
	if err != nil {
		return nil
	}
	var objs []pwObject
	if json.Unmarshal(out, &objs) != nil {
		return nil
	}
	var ns []pwNode
	for _, o := range objs {
		if n, ok := o.node(); ok {
			ns = append(ns, n)
		}
	}
	return ns
}

// MicAppsSupported: PipeWire names the apps capturing audio.
func MicAppsSupported() bool { return havePipeWire }

// MicApps lists the apps capturing from a microphone now.
func MicApps() []App {
	mu.Lock()
	defer mu.Unlock()
	var apps []App
	for _, n := range nodes {
		if n.Class != "Stream/Input/Audio" || n.State != "running" || n.CaptureSink {
			continue
		}
		name := n.App
		if name == "" {
			name = n.Name
		}
		apps = append(apps, App{PID: n.PID, BundleID: name})
	}
	sort.Slice(apps, func(i, j int) bool { return apps[i].BundleID < apps[j].BundleID })
	return apps
}

func send(e Event) {
	select {
	case events <- e:
	default: // the reader is far behind; the next poll catches up
	}
}

// --- /dev/video* ---

func videoID(dev string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(dev))
	return h.Sum32()
}

// videoName: "/dev/video0" -> "Integrated Camera (video0)".
func videoName(dev string) string {
	base := filepath.Base(dev)
	b, err := os.ReadFile("/sys/class/video4linux/" + base + "/name")
	if err != nil {
		return base
	}
	return strings.TrimSpace(string(b)) + " (" + base + ")"
}

// videoHolders maps each open /dev/video* to the processes holding it, as
// "name (pid)". Only this person's processes are visible, which is what counts.
func videoHolders() map[string][]string {
	held := map[string][]string{}
	self := strconv.Itoa(os.Getpid())
	procs, _ := filepath.Glob("/proc/[0-9]*")
	for _, p := range procs {
		pid := filepath.Base(p)
		if pid == self {
			continue
		}
		fds, err := os.ReadDir(p + "/fd")
		if err != nil {
			continue
		}
		var comm string
		for _, fd := range fds {
			target, err := os.Readlink(p + "/fd/" + fd.Name())
			if err != nil || !strings.HasPrefix(target, "/dev/video") {
				continue
			}
			if comm == "" {
				b, _ := os.ReadFile(p + "/comm")
				comm = strings.TrimSpace(string(b))
			}
			entry := fmt.Sprintf("%s (%s)", comm, pid)
			if l := held[target]; len(l) == 0 || l[len(l)-1] != entry {
				held[target] = append(l, entry)
			}
		}
	}
	return held
}

// scanVideo reads every /dev/video* device's state (Source left unset).
func scanVideo() []Event {
	devs, _ := filepath.Glob("/dev/video*")
	holders := videoHolders()
	out := make([]Event, 0, len(devs))
	for _, d := range devs {
		name := videoName(d)
		if h := holders[d]; len(h) > 0 {
			name += " by " + strings.Join(h, ", ")
		}
		out = append(out, Event{Kind: Camera, ID: videoID(d), Name: name, InUse: len(holders[d]) > 0})
	}
	return out
}

// watchVideo uses inotify: open and close on each /dev/video*, and create and
// delete in /dev for cameras being plugged in or out. Any of them triggers a
// rescan.
func watchVideo() error {
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC)
	if err != nil {
		return err
	}
	if _, err := unix.InotifyAddWatch(fd, "/dev", unix.IN_CREATE|unix.IN_DELETE); err != nil {
		unix.Close(fd)
		return err
	}
	addDevices := func() {
		devs, _ := filepath.Glob("/dev/video*")
		for _, d := range devs {
			// Adding the same watch twice just returns the existing one.
			_, _ = unix.InotifyAddWatch(fd, d, unix.IN_OPEN|unix.IN_CLOSE)
		}
	}
	addDevices()
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, err := unix.Read(fd, buf)
			if err != nil {
				if errors.Is(err, unix.EINTR) {
					continue
				}
				return
			}
			if n <= 0 {
				continue
			}
			// Which event doesn't matter: something about the cameras changed.
			// Rescan at once (an open is reported after it completed); pausing
			// here only lets the backstop poll get there first.
			addDevices()
			reportVideoChanges()
		}
	}()
	return nil
}

// reportVideoChanges rescans /dev/video* and sends a Listener event for each
// camera whose state changed since the listener last reported it.
func reportVideoChanges() {
	now := scanVideo()
	mu.Lock()
	defer mu.Unlock()
	present := map[string]bool{}
	for _, e := range now {
		k := e.Key()
		present[k] = true
		if prev, ok := reported[k]; ok && prev.InUse == e.InUse {
			continue
		}
		reported[k] = e
		e.Source = Listener
		send(e)
	}
	for k, e := range reported {
		if e.Kind != Camera || present[k] || isPipeWireDevice(k) {
			continue
		}
		delete(reported, k)
		e.Source, e.InUse = Removed, false
		send(e)
	}
}

// isPipeWireDevice: the key belongs to a PipeWire node, not a /dev/video* file.
func isPipeWireDevice(key string) bool {
	for _, n := range nodes {
		if e, ok := n.device(); ok && e.Key() == key {
			return true
		}
	}
	return false
}
