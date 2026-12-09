//go:build (darwin && !ios) || (linux && !android) || windows

package mpv

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

const (
	formatString = 1
	formatFlag   = 3
	formatInt64  = 4
	formatDouble = 5
	formatNode   = 6
	formatArray  = 7
	formatMap    = 8
)

const errorOptionNotFound = -5 // MPV_ERROR_OPTION_NOT_FOUND

type library struct {
	version         func() uintptr
	apiMinor        uint16
	create          func() uintptr
	initialize      func(uintptr) int32
	setOption       func(uintptr, string, string) int32
	command         func(uintptr, []*byte) int32
	commandNode     func(uintptr, *inputNode, *nativeNode) int32
	getProperty     func(uintptr, string, int32, *nativeNode) int32
	observeProperty func(uintptr, uint64, string, int32) int32
	waitEvent       func(uintptr, float64) *nativeEvent
	wakeup          func(uintptr)
	destroy         func(uintptr)
	freeNode        func(*nativeNode)
	errorString     func(int32) string
	timeNS          func(uintptr) int64
	renderCreate    func(*uintptr, uintptr, *renderParam) int32
	renderUpdateCB  func(uintptr, uintptr, uintptr)
	renderUpdate    func(uintptr) uint64
	renderGetInfo   func(uintptr, renderInfoParam) int32
	render          func(uintptr, *renderParam) int32
	renderFree      func(uintptr)
}

var loadedLibraries = struct {
	sync.Mutex
	byPath map[string]*library
}{byPath: make(map[string]*library)}

func load(path string) (*library, error) {
	loadedLibraries.Lock()
	defer loadedLibraries.Unlock()
	if lib := loadedLibraries.byPath[path]; lib != nil {
		return lib, nil
	}
	candidates := []string{path}
	if path == "" {
		candidates = libraryPaths()
	}
	var errs []error
	for _, candidate := range candidates {
		lib, err := loadLibrary(candidate)
		if err == nil {
			// Keep the dylib loaded for the process. FFmpeg and mpv use process-wide state.
			loadedLibraries.byPath[path] = lib
			return lib, nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", candidate, err))
	}
	return nil, fmt.Errorf("load libmpv: %w", errors.Join(errs...))
}

func loadLibrary(path string) (*library, error) {
	if strings.ContainsRune(path, 0) {
		return nil, errors.New("NUL in library path")
	}
	symbolAddr, closeLibrary, err := openLibrary(path)
	if err != nil {
		return nil, err
	}
	a := new(library)
	for _, symbol := range []struct {
		name   string
		target any
	}{
		{"mpv_client_api_version", &a.version},
		{"mpv_create", &a.create},
		{"mpv_initialize", &a.initialize},
		{"mpv_set_option_string", &a.setOption},
		{"mpv_command", &a.command},
		{"mpv_command_node", &a.commandNode},
		{"mpv_get_property", &a.getProperty},
		{"mpv_observe_property", &a.observeProperty},
		{"mpv_wait_event", &a.waitEvent},
		{"mpv_wakeup", &a.wakeup},
		{"mpv_terminate_destroy", &a.destroy},
		{"mpv_free_node_contents", &a.freeNode},
		{"mpv_error_string", &a.errorString},
		{"mpv_get_time_ns", &a.timeNS},
		{"mpv_render_context_create", &a.renderCreate},
		{"mpv_render_context_set_update_callback", &a.renderUpdateCB},
		{"mpv_render_context_update", &a.renderUpdate},
		{"mpv_render_context_get_info", &a.renderGetInfo},
		{"mpv_render_context_render", &a.render},
		{"mpv_render_context_free", &a.renderFree},
	} {
		addr, err := symbolAddr(symbol.name)
		if err != nil {
			closeLibrary()
			return nil, fmt.Errorf("%s: %w", symbol.name, err)
		}
		purego.RegisterFunc(symbol.target, addr)
	}
	v := a.version()
	a.apiMinor = uint16(v)
	if v>>16 != 2 || a.apiMinor < 2 {
		closeLibrary()
		return nil, fmt.Errorf("libmpv client API %d.%d, require 2.2 or newer in major version 2", v>>16, v&0xffff)
	}
	return a, nil
}

func (a *library) check(operation string, status int32) error {
	if status >= 0 {
		return nil
	}
	return fmt.Errorf("mpv %s: %s (%d)", operation, a.errorString(status), status)
}

type client struct {
	api        *library
	handle     uintptr
	life       sync.Mutex
	references int
	closing    bool
}

func New(path string, options []Option) (Client, error) {
	api, err := load(path)
	if err != nil {
		return nil, err
	}
	handle := api.create()
	if handle == 0 {
		return nil, errors.New("mpv: could not create player")
	}
	for _, opt := range options {
		status := api.setOption(handle, opt.Name, opt.Value)
		// Builds without a scripting engine can omit both script toggles.
		if status == errorOptionNotFound && opt.Value == "no" && (opt.Name == "load-scripts" || opt.Name == "osc") {
			continue
		}
		if err := api.check("set "+opt.Name, status); err != nil {
			api.destroy(handle)
			return nil, err
		}
	}
	if err := api.check("initialize", api.initialize(handle)); err != nil {
		api.destroy(handle)
		return nil, err
	}
	return &client{api: api, handle: handle, references: 1}, nil
}

func (c *client) Load(source string, options []Option) (int64, error) {
	args := []inputNode{inputString("loadfile"), inputString(source), inputString("replace")}
	// The insertion index was added in mpv 0.38, before the options map.
	if c.api.apiMinor >= 3 {
		args = append(args, inputString("-1"))
	}
	if len(options) != 0 {
		values := make([]inputNode, len(options))
		keys := make([]*byte, len(options))
		for i, opt := range options {
			keys[i] = cString(opt.Name)
			values[i] = inputString(opt.Value)
		}
		opts := &inputList{count: int32(len(values)), values: &values[0], keys: &keys[0]}
		args = append(args, inputNode{data: unsafe.Pointer(opts), format: formatMap})
	}
	list := &inputList{count: int32(len(args)), values: &args[0]}
	node := inputNode{data: unsafe.Pointer(list), format: formatArray}
	var result nativeNode
	status := c.api.commandNode(c.handle, &node, &result)
	runtime.KeepAlive(node)
	if err := c.api.check("loadfile", status); err != nil {
		return 0, err
	}
	defer c.api.freeNode(&result)
	data, _ := result.value().(map[string]any)
	entry, ok := data["playlist_entry_id"].(int64)
	if !ok {
		return 0, errors.New("mpv loadfile: missing playlist entry ID")
	}
	return entry, nil
}

func (c *client) Command(args ...string) error {
	argv := make([]*byte, len(args)+1)
	for i, arg := range args {
		if strings.ContainsRune(arg, 0) {
			return fmt.Errorf("mpv %s: NUL in command argument", args[0])
		}
		argv[i] = cString(arg)
	}
	return c.api.check(args[0], c.api.command(c.handle, argv))
}

func (c *client) Property(name string) (any, error) {
	var node nativeNode
	status := c.api.getProperty(c.handle, name, formatNode, &node)
	if status == -10 { // MPV_ERROR_PROPERTY_UNAVAILABLE
		return nil, ErrPropertyUnavailable
	}
	if err := c.api.check("get "+name, status); err != nil {
		return nil, err
	}
	defer c.api.freeNode(&node)
	return node.value(), nil
}

func (c *client) Observe(name string) error {
	// Observe invalidations to avoid applying a value queued for a previous file.
	return c.api.check("observe "+name, c.api.observeProperty(c.handle, 0, name, 0))
}

func (c *client) Wakeup() { c.api.wakeup(c.handle) }

// A GL session can outlive Player.Close until GTK next enters its context.
func (c *client) retain() bool {
	c.life.Lock()
	defer c.life.Unlock()
	if c.closing {
		return false
	}
	c.references++
	return true
}

func (c *client) release() {
	c.life.Lock()
	c.references--
	last := c.references == 0
	c.life.Unlock()
	if last {
		c.api.destroy(c.handle)
	}
}

func (c *client) Close() {
	c.life.Lock()
	if c.closing {
		c.life.Unlock()
		return
	}
	c.closing = true
	c.life.Unlock()
	c.release()
}

type nativeEvent struct {
	id, status int32
	reply      uint64
	data       unsafe.Pointer
}

type nativeEndFile struct {
	reason, status     int32
	entry, insertEntry int64
	insertCount        int32
}

func (c *client) Wait() Event {
	// mpv owns this memory until the next wait. Copy everything we return.
	for {
		event := c.api.waitEvent(c.handle, -1)
		switch event.id {
		case 0:
			return Event{Kind: None}
		case 1:
			return Event{Kind: Shutdown, Err: errors.New("mpv: player shut down")}
		case 6:
			return Event{Kind: StartFile, Entry: *(*int64)(event.data)}
		case 7:
			data := (*nativeEndFile)(event.data)
			result := Event{Kind: EndFile, Entry: data.entry}
			switch data.reason {
			case 0:
				result.End = EndEOF
			case 4:
				result.End = EndError
				result.Err = c.api.check("playback", data.status)
			case 5:
				result.End = EndRedirect
				result.InsertEntry, result.InsertCount = data.insertEntry, data.insertCount
			}
			return result
		case 8:
			return Event{Kind: FileLoaded}
		case 20:
			return Event{Kind: Seek}
		case 21:
			return Event{Kind: PlaybackRestart}
		case 22:
			return Event{Kind: PropertyChanged, Property: copyCString(*(**byte)(event.data))}
		case 24:
			return Event{Kind: Overflow, Err: errors.New("mpv: event queue overflow")}
		}
	}
}

// Input variants contain only Go pointers to C-shaped data and are retained
// until the synchronous call returns. Output nodes mirror mpv_node's union;
// the bits can represent either a number or a pointer to mpv-owned memory.
type inputNode struct {
	data   unsafe.Pointer
	format int32
}

type inputList struct {
	count  int32
	values *inputNode
	keys   **byte
}

type nativeNode struct {
	data   uint64
	format int32
}

type nodeList struct {
	count  int32
	values *nativeNode
	keys   **byte
}

func inputString(s string) inputNode {
	return inputNode{format: formatString, data: unsafe.Pointer(cString(s))}
}

func cString(s string) *byte { return &[]byte(s + "\x00")[0] }

func copyCString(p *byte) string {
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

func (n *nativeNode) value() any {
	switch n.format {
	case formatString:
		return copyCString(*(**byte)(unsafe.Pointer(&n.data)))
	case formatFlag:
		return *(*int32)(unsafe.Pointer(&n.data)) != 0
	case formatInt64:
		return int64(n.data)
	case formatDouble:
		return *(*float64)(unsafe.Pointer(&n.data))
	case formatArray, formatMap:
		list := *(**nodeList)(unsafe.Pointer(&n.data))
		values := unsafe.Slice(list.values, list.count)
		if n.format == formatArray {
			out := make([]any, len(values))
			for i := range values {
				out[i] = values[i].value()
			}
			return out
		}
		out := make(map[string]any, len(values))
		for i, key := range unsafe.Slice(list.keys, list.count) {
			out[copyCString(key)] = values[i].value()
		}
		return out
	}
	return nil
}
