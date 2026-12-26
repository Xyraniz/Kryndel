Warning: truncated output (original token count: 34723)
Total output lines: 4903

package kry

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	mrand "math/rand"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/Xyraniz/Kryndel/internal/platform"
)

type ValueKind int

const (
	VNil ValueKind = iota
	VInt
	VUInt
	VFloat
	VBool
	VString
	VBytes
	VArray
	VStruct
	VEnum
	VOption
	VResult
	VChannel
	VThread
	VMap
	VSet
	VJSON
	VWebSocket
	VActor
	VShared
	VTaskGroup
	VRegex
	VRandom
	VSQLite
	VTCP
	VTCPListener
	VUDP
	VFFILibrary
	VFFISymbol
	VFFIBuffer
	VTailCall
	VFunction
)

type regexHandle struct{ re *regexp.Regexp }

type randomHandle struct {
	mu  sync.Mutex
	rng *mrand.Rand
}

type sqliteHandle struct {
	mu     sync.Mutex
	db     *sql.DB
	closed bool
}

type tcpSocketHandle struct {
	mu     sync.Mutex
	conn   net.Conn
	closed bool
}

type tcpListenerHandle struct {
	mu       sync.Mutex
	listener net.Listener
	closed   bool
}

type udpSocketHandle struct {
	mu     sync.Mutex
	conn   *net.UDPConn
	closed bool
}

type ffiLibraryHandle struct {
	mu     sync.Mutex
	handle uintptr
	closed bool
}

type ffiSymbolHandle struct {
	library *ffiLibraryHandle
	address uintptr
	name    string
}

type ffiBufferHandle struct {
	mu     sync.Mutex
	data   []byte
	length int
	closed bool
}

// persistentArray is the backing store for arrays produced by array_set and
// array_push. Kryndel arrays are immutable values, so a replacement may
// safely share all chunks except the one containing the changed element. The
// chunk tree makes the chunk index persistent too; copying a slice of every
// chunk pointer on each update would merely move the same O(n^2) problem up a
// level for large compiler state arrays.
const persistentArrayChunkSize = 32

type persistentArrayTree struct {
	left  *persistentArrayTree
	right *persistentArrayTree
	chunk []Value
}

type persistentArray struct {
	once       sync.Once
	root       *persistentArrayTree
	height     int
	chunkCount int
	flat       []Value
	length     int
}

var ffiBuffers = struct {
	sync.RWMutex
	next int64
	byID map[int64]*ffiBufferHandle
}{next: -1, byID: make(map[int64]*ffiBufferHandle)}

type Value struct {
	Kind       ValueKind
	I          int64
	U          uint64
	UBits      uint8
	F          float64
	Bool       bool
	S          string
	JSON       any
	JSONReady  bool
	Bytes      []byte
	Array      []Value
	ArrayStore *persistentArray
	Struct     *StructDecl
	StructType *Type
	Fields     []Value
	Enum       *EnumDecl
	Variant    string
	Present    bool
	OK         bool
	Inner      *Value
	Ch         *Channel
	Th         *Thread
	Map        []MapEntry
	Set        []Value
	WS         *websocketConn
	Actor      *Actor
	Shared     *SharedCell
	Group      *TaskGroup
	Regex      *regexHandle
	Random     *randomHandle
	SQLite     *sqliteHandle
	TCP        *tcpSocketHandle
	TCPList    *tcpListenerHandle
	UDP        *udpSocketHandle
	FFILib     *ffiLibraryHandle
	FFISym     *ffiSymbolHandle
	FFIBuf     *ffiBufferHandle
	Callable   *FunctionValue
	Tail       *TailCall
}

type FunctionValue struct {
	Function    *Function
	Environment *RunScope
}

type MapEntry struct{ Key, Value Value }

func nilVal() Value        { return Value{Kind: VNil} }
func intVal(v int64) Value { return Value{Kind: VInt, I: v} }
func uintVal(bits uint8, v uint64) Value {
	if bits < 64 {
		v &= (uint64(1) << bits) - 1
	}
	return Value{Kind: VUInt, U: v, UBits: bits}
}
func floatVal(v float64) Value { return Value{Kind: VFloat, F: v} }
func boolVal(v bool) Value     { return Value{Kind: VBool, Bool: v} }
func stringVal(v string) Value { return Value{Kind: VString, S: v} }
func bytesVal(v []byte) Value  { p := append([]byte(nil), v...); return Value{Kind: VBytes, Bytes: p} }

// Arrays, structs, maps, and sets are persistent values in Kryndel: the
// language exposes no operation that mutates their backing storage in place.
// Keep the slice supplied by the caller instead of copying it here. Producers
// that change a collection already allocate a fresh slice before calling the
// constructor, while reads and function argument passing can share immutable
// storage safely. This is important for compiler workloads, where assembler
// states contain large byte arrays and are passed through many pure helpers.
func arrVal(v []Value) Value { return Value{Kind: VArray, Array: v} }

func arrayLength(v Value) int {
	if v.ArrayStore != nil {
		return v.ArrayStore.length
	}
	return len(v.Array)
}

func arrayValues(v Value) []Value {
	if v.ArrayStore == nil {
		return v.Array
	}
	store := v.ArrayStore
	store.once.Do(func() {
		if store.length == 0 {
			store.flat = []Value{}
			return
		}
		out := make([]Value, store.length)
		at := 0
		for i := 0; i < store.chunkCount; i++ {
			at += copy(out[at:], arrayTreeChunk(store.root, store.height, i))
		}
		store.flat = out
	})
	return store.flat
}

func arrayAt(v Value, index int) Value {
	if v.ArrayStore == nil {
		return v.Array[index]
	}
	store := v.ArrayStore
	chunk := index / persistentArrayChunkSize
	offset := index % persistentArrayChunkSize
	return arrayTreeChunk(store.root, store.height, chunk)[offset]
}

func arrayTreeChunk(root *persistentArrayTree, height, index int) []Value {
	node := root
	for level := height; level > 0; level-- {
		if index&(1<<(level-1)) == 0 {
			node = node.left
		} else {
			node = node.right
		}
	}
	return node.chunk
}

func arrayTreeSet(root *persistentArrayTree, height, index int, chunk []Value) *persistentArrayTree {
	if height == 0 {
		return &persistentArrayTree{chunk: chunk}
	}
	if root == nil {
		root = &persistentArrayTree{}
	}
	if index&(1<<(height-1)) == 0 {
		return &persistentArrayTree{left: arrayTreeSet(root.left, height-1, index, chunk), right: root.right}
	}
	return &persistentArrayTree{left: root.left, right: arrayTreeSet(root.right, height-1, index, chunk)}
}

func arrayTreeHeight(chunkCount int) int {
	height := 0
	capacity := 1
	for capacity < chunkCount {
		capacity <<= 1
		height++
	}
	return height
}

func arrayTreeBuild(chunks [][]Value, start, height int) *persistentArrayTree {
	if height == 0 {
		if start >= len(chunks) {
			return nil
		}
		return &persistentArrayTree{chunk: chunks[start]}
	}
	half := 1 << (height - 1)
	left := arrayTreeBuild(chunks, start, height-1)
	right := arrayTreeBuild(chunks, start+half, height-1)
	if left == nil && right == nil {
		return nil
	}
	return &persistentArrayTree{left: left, right: right}
}

func persistentArrayFor(v Value) *persistentArray {
	if v.ArrayStore != nil {
		return v.ArrayStore
	}
	values := v.Array
	chunks := make([][]Value, 0, (len(values)+persistentArrayChunkSize-1)/persistentArrayChunkSize)
	for start := 0; start < len(values); start += persistentArrayChunkSize {
		end := start + persistentArrayChunkSize
		if end > len(values) {
			end = len(values)
		}
		chunks = append(chunks, values[start:end])
	}
	height := arrayTreeHeight(len(chunks))
	return &persistentArray{root: arrayTreeBuild(chunks, 0, height), height: height, chunkCount: len(chunks), length: len(values), flat: values}
}

func persistentArraySet(v Value, index int, replacement Value) Value {
	base := persistentArrayFor(v)
	chunkIndex := index / persistentArrayChunkSize
	chunk := append([]Value(nil), arrayTreeChunk(base.root, base.height, chunkIndex)...)
	chunk[index%persistentArrayChunkSize] = replacement
	return Value{Kind: VArray, ArrayStore: &persistentArray{
		root:       arrayTreeSet(base.root, base.height, chunkIndex, chunk),
		height:     base.height,
		chunkCount: base.chunkCount,
		length:     base.length,
	}}
}

func persistentArrayAppend(v Value, item Value) Value {
	base := persistentArrayFor(v)
	if base.chunkCount == 0 {
		return Value{Kind: VArray, ArrayStore: &persistentArray{
			root:       &persistentArrayTree{chunk: []Value{item}},
			height:     0,
			chunkCount: 1,
			length:     1,
		}}
	}
	chunkIndex := base.chunkCount - 1
	var root *persistentArrayTree
	height := base.height
	chunkCount := base.chunkCount
	last := arrayTreeChunk(base.root, base.height, chunkIndex)
	if len(last) < persistentArrayChunkSize {
		updated := append([]Value(nil), last...)
		updated = append(updated, item)
		root = arrayTreeSet(base.root, base.height, chunkIndex, updated)
	} else {
		chunkIndex = base.chunkCount
		if base.chunkCount >= 1<<base.height {
			root = &persistentArrayTree{left: base.root}
			height++
		} else {
			root = base.root
		}
		root = arrayTreeSet(root, height, chunkIndex, []Value{item})
		chunkCount++
	}
	return Value{Kind: VArray, ArrayStore: &persistentArray{
		root:       root,
		height:     height,
		chunkCount: chunkCount,
		length:     base.length + 1,
	}}
}

func optVal(p bool, v Value) Value {
	r := Value{Kind: VOption, Present: p}
	if p {
		// Option payloads are immutable language values. Keep the payload
		// shallow here; recursively cloning nested Results/Options makes every
		// parser helper copy the entire compiler state graph.
		x := v
		r.Inner = &x
	}
	return r
}
func resVal(ok bool, v Value) Value {
	// Result payloads are immutable language values. Collection-producing
	// operations already allocate their replacement collection, so a shallow
	// payload copy preserves value semantics without an O(n) graph clone.
	x := v
	return Value{Kind: VResult, OK: ok, Inner: &x}
}
func display(v Value) string {
	switch v.Kind {
	case VNil:
		return "nil"
	case VInt:
		return strconv.FormatInt(v.I, 10)
	case VUInt:
		return strconv.FormatUint(v.U, 10)
	case VFloat:
		return strconv.FormatFloat(v.F, 'g', -1, 64)
	case VBool:
		if v.Bool {
			return "true"
		}
		return "false"
	case VString, VJSON:
		if v.Kind == VJSON {
			return jsonText(v)
		}
		return v.S
	case VBytes:
		return fmt.Sprintf("<Bytes:%d>", len(v.Bytes))
	case VArray:
		var b strings.Builder
		b.WriteByte('[')
		for i, x := range arrayValues(v) {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(display(x))
		}
		b.WriteByte(']')
		return b.String()
	case VStruct:
		var b strings.Builder
		if v.StructType != nil {
			b.WriteString(v.StructType.String())
		} else {
			b.WriteString(v.Struct.Name)
		}
		b.WriteByte('{')
		for i, f := range v.Struct.Fields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(f.Name)
			b.WriteString(": ")
			b.WriteString(display(v.Fields[i]))
		}
		b.WriteByte('}')
		return b.String()
	case VEnum:
		return v.Enum.Name + "::" + v.Variant
	case VOption:
		if !v.Present {
			return "none"
		}
		return "some(" + display(*v.Inner) + ")"
	case VResult:
		if v.OK {
			return "ok(" + display(*v.Inner) + ")"
		}
		return "err(" + display(*v.Inner) + ")"
	case VChannel:
		return "<Channel>"
	case VThread:
		return "<Thread>"
	case VWebSocket:
		return "<WebSocket>"
	case VActor:
		return "<Actor>"
	case VShared:
		return "<Shared>"
	case VTaskGroup:
		return "<TaskGroup>"
	case VRegex:
		return "<Regex>"
	case VRandom:
		return "<Random>"
	case VSQLite:
		return "<SQLite>"
	case VTCP:
		return "<TcpSocket>"
	case VTCPListener:
		return "<TcpListener>"
	case VUDP:
		return "<UdpSocket>"
	case VFFILibrary:
		return "<FFILibrary>"
	case VFFISymbol:
		return "<FFISymbol>"
	case VFFIBuffer:
		return "<FFIBuffer>"
	case VTailCall:
		return "<tail-call>"
	case VFunction:
		if v.Callable != nil && v.Callable.Function != nil {
			return "<function " + v.Callable.Function.Name + ">"
		}
		return "<function>"
	case VMap:
		var b strings.Builder
		b.WriteString("{")
		for i, x := range v.Map {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(display(x.Key))
			b.WriteString(": ")
			b.WriteString(display(x.Value))
		}
		b.WriteString("}")
		return b.String()
	case VSet:
		var b strings.Builder
		b.WriteString("|{")
		for i, x := range v.Set {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(display(x))
		}
		b.WriteString("}|")
		return b.String()
	}

	return "<invalid>"
}
func cloneValue(v Value) Value {
	switch v.Kind {
	case VString:
		return stringVal(v.S)
	case VJSON:
		return Value{Kind: VJSON, S: v.S, JSON: v.JSON, JSONReady: v.JSONReady}
	case VWebSocket:
		return v
	case VActor:
		return v
	case VShared:
		return v
	case VTaskGroup:
		return v
	case VRegex:
		return v
	case VRandom:
		return v
	case VSQLite, VTCP, VTCPListener, VUDP:
		return v
	case VFFILibrary, VFFISymbol, VFFIBuffer:
		return v
	case VTailCall:
		return v
	case VBytes:
		return bytesVal(v.Bytes)
	case VArray:
		return Value{Kind: VArray, Array: v.Array, ArrayStore: v.ArrayStore}
	case VStruct:
		return Value{Kind: VStruct, Struct: v.Struct, StructType: v.StructType, Fields: v.Fields}
	case VOption:
		return v
	case VResult:
		return v
	case VMap:
		return Value{Kind: VMap, Map: v.Map}
	case VSet:
		return Value{Kind: VSet, Set: v.Set}
	default:

		return v
	}
}

// lessValue orders Int, Float, and String values for array_sort. Values of
// other kinds compare by their display form so sorting never panics.
func lessValue(a, b Value) bool {
	switch {
	case a.Kind == VInt && b.Kind == VInt:
		return a.I < b.I
	case a.Kind == VFloat && b.Kind == VFloat:
		return a.F < b.F
	case a.Kind == VInt && b.Kind == VFloat:
		return float64(a.I) < b.F
	case a.Kind == VFloat && b.Kind == VInt:
		return a.F < float64(b.I)
	case a.Kind == VUInt && b.Kind == VUInt:
		return a.U < b.U
	case a.Kind == VString && b.Kind == VString:
		return a.S < b.S
	default:
		return display(a) < display(b)
	}
}

func equalValue(a, b Value) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case VNil:
		return true
	case VInt:
		return a.I == b.I
	case VUInt:
		return a.UBits == b.UBits && a.U == b.U
	case VFloat:
		return a.F == b.F
	case VBool:
		return a.Bool == b.Bool
	case VString, VJSON:
		if a.Kind == VJSON {
			return jsonText(a) == jsonText(b)
		}
		return a.S == b.S
	case VBytes:
		return string(a.Bytes) == string(b.Bytes)
	case VArray:
		if arrayLength(a) != arrayLength(b) {
			return false
		}
		for i := 0; i < arrayLength(a); i++ {
			if !equalValue(arrayAt(a, i), arrayAt(b, i)) {
				return false
			}
		}
		return true
	case VStruct:
		if a.Struct != b.Struct || (a.StructType != nil || b.StructType != nil) && !typeEqual(a.StructType, b.StructType) || len(a.Fields) != len(b.Fields) {
			return false
		}
		for i := range a.Fields {
			if !equalValue(a.Fields[i], b.Fields[i]) {
				return false
			}
		}
		return true
	case VEnum:
		return a.Enum == b.Enum && a.Variant == b.Variant
	case VOption:
		if a.Present != b.Present {
			return false
		}
		return !a.Present || equalValue(*a.Inner, *b.Inner)
	case VResult:
		return a.OK == b.OK && equalValue(*a.Inner, *b.Inner)
	case VChannel:
		return a.Ch == b.Ch
	case VThread:
		return a.Th == b.Th
	case VMap:
		if len(a.Map) != len(b.Map) {
			return false
		}
		for i := range a.Map {
			if !equalValue(a.Map[i].Key, b.Map[i].Key) || !equalValue(a.Map[i].Value, b.Map[i].Value) {
				return false
			}
		}
		return true
	case VWebSocket:
		return a.WS == b.WS
	case VActor:
		return a.Actor == b.Actor
	case VShared:
		return a.Shared == b.Shared
	case VTaskGroup:
		return a.Group == b.Group
	case VRegex:
		return a.Regex == b.Regex
	case VRandom:
		return a.Random == b.Random
	case VSQLite:
		return a.SQLite == b.SQLite
	case VTCP:
		return a.TCP == b.TCP
	case VTCPListener:
		return a.TCPList == b.TCPList
	case VUDP:
		return a.UDP == b.UDP
	case VFFILibrary:
		return a.FFILib == b.FFILib
	case VFFISymbol:
		return a.FFISym == b.FFISym
	case VFFIBuffer:
		return a.FFIBuf == b.FFIBuf
	case VTailCall:
		return a.Tail == b.Tail
	case VFunction:
		return a.Callable == b.Callable
	case VSet:
		if len(a.Set) != len(b.Set) {

			return false
		}
		for i := range a.Set {
			if !equalValue(a.Set[i], b.Set[i]) {
				return false
			}
		}
		return true
	}

	return false
}
func copyableValue(v Value, depth int) bool {
	if depth > 128 {
		return false
	}
	switch v.Kind {
	case VNil, VInt, VUInt, VFloat, VBool, VString, VBytes, VEnum, VJSON:
		return true
	case VArray:
		for _, x := range arrayValues(v) {
			if !copyableValue(x, depth+1) {
				return false
			}
		}
		return true
	case VStruct:
		for _, x := range v.Fields {
			if !copyableValue(x, depth+1) {
				return false
			}
		}
		return true
	case VOption:
		return !v.Present || copyableValue(*v.Inner, depth+1)
	case VResult:
		return copyableValue(*v.Inner, depth+1)
	case VMap:
		for _, x := range v.Map {
			if !copyableValue(x.Key, depth+1) || !copyableValue(x.Value, depth+1) {
				return false
			}
		}
		return true
	case VSet:
		for _, x := range v.Set {
			if !copyableValue(x, depth+1) {
				return false
			}
		}
		return true
	case VWebSocket:
		return false
	case VActor:
		return false
	case VShared:
		return true
	case VTaskGroup:
		return false
	default:

		return false
	}
}

type ExecContext struct {
	Ctx          context.Context
	Cancel       context.CancelFunc
	Lim          Limits
	Instructions uint64
	Memory       int64
	Calls        int
	Output       int64
	shared       *executionBudget
}

type executionBudget struct {
	instructions atomic.Uint64
	memory       atomic.Int64
}

func (x *ExecContext) shareBudget() *executionBudget {
	if x.shared == nil {
		x.shared = &executionBudget{}
		x.shared.instructions.Store(x.Instructions)
		x.shared.memory.Store(x.Memory)
	}
	return x.shared
}

func (x *ExecContext) step(src *Source, line, col int) *Diagnostic {
	if x.shared == nil {
		if x.Instructions >= x.Lim.MaxInstructions {
			return Diag(CatResource, src, line, col, "instruction limit exceeded")
		}
	} else {
		for {
			used := x.shared.instructions.Load()
			if used >= x.Lim.MaxInstructions {
				return Diag(CatResource, src, line, col, "instruction limit exceeded")
			}
			if x.shared.instructions.CompareAndSwap(used, used+1) {
				break
			}
		}
	}
	x.Instructions++
	return x.contextFailure(src, line, col)
}
func (x *ExecContext) contextFailure(src *Source, line, col int) *Diagnostic {
	select {
	case <-x.Ctx.Done():
		if errors.Is(x.Ctx.Err(), context.DeadlineExceeded) {
			return Diag(CatResource, src, line, col, "wall-clock execution limit exceeded")
		}
		return Diag(CatRuntime, src, line, col, "execution cancelled")
	default:
		return nil
	}
}

// At a blocking or execution boundary the deadline may already have passed
// before the context's timer goroutine has published cancellation.
func (x *ExecContext) boundaryFailure(src *Source, line, col int) *Diagnostic {
	if diagnostic := x.contextFailure(src, line, col); diagnostic != nil {
		return diagnostic
	}
	if deadline, ok := x.Ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return Diag(CatResource, src, line, col, "wall-clock execution limit exceeded")
	}
	return nil
}
func (x *ExecContext) account(n int64, src *Source, line, col int) *Diagnostic {
	if n < 0 || n > x.Lim.MaxMemoryBytes {
		return Diag(CatResource, src, line, col, "memory budget exceeded")
	}
	if x.shared == nil {
		if x.Memory > x.Lim.MaxMemoryBytes-n {
			return Diag(CatResource, src, line, col, "memory budget exceeded")
		}
	} else {
		for {
			used := x.shared.memory.Load()
			if used > x.Lim.MaxMemoryBytes-n {
				return Diag(CatResource, src, line, col, "memory budget exceeded")
			}
			if x.shared.memory.CompareAndSwap(used, used+n) {
				break
			}
		}
	}
	x.Memory += n
	return nil
}

type Channel struct {
	Data   chan Value
	Done   chan struct{}
	mu     sync.Mutex
	Closed bool
}

func newChannel(capacity int) *Channel {
	if capacity < 1 {
		capacity = 1
	}
	return &Channel{Data: make(chan Value, capacity), Done: make(chan struct{})}
}
func (c *Channel) close() {
	c.mu.Lock()
	if !c.Closed {
		c.Closed = true
		close(c.Done)
	}
	c.mu.Unlock()
}
func (c *Channel) isClosed() bool { c.mu.Lock(); defer c.mu.Unlock(); return c.Closed }

type Actor struct {
	Mailbox *Channel
}

type SharedCell struct {
	mu    sync.RWMutex
	value Value
}

type TaskGroup struct {
	mu        sync.Mutex
	threads   []*Thread
	cancelled bool
}

type TailCall struct {
	Function         *Function
	Environment      *RunScope
	Receiver         *Value
	Args             []Value
	GenericArguments []*Type
}

type Thread struct {
	Done   chan struct{}
	Cancel context.CancelFunc
	mu     sync.Mutex
	Result Value
	Diag   *Diagnostic
	Joined bool
}
type DispatchEntry struct {
	Handler  string
	Priority int64
}
type Runtime struct {
	Prog              *Program
	Checker           *Checker
	mir               *ValidatedMIR
	astOracle         bool
	kirScope          *kirExecScope
	kirExecutor       *kirExecutor
	output            io.Writer
	Funcs             map[string]*Function
	Args              []string
	Global            *RunScope
	Lim               Limits
	Sandbox           Sandbox
	Ctx               *ExecContext
	Channels          []*Channel
	Threads           []*Thread
	Dispatch          map[string][]DispatchEntry
	dispatchMu        sync.RWMutex
	sharedDispatchMu  *sync.RWMutex
	nextTimerID       int64
	Worker            bool
	propagated        *Value
	shutdownOnce      sync.Once
	resourceMu        sync.Mutex
	kirOutputMu       sync.Mutex
	resources         []runtimeResource
	discordRates      *discordRateLimiter
	discordCache      *discordObjectCache
	discordAPIBaseURL string
	discordGateway    *discordGatewayState
	debugger          *Debugger
	debugFrames       []StackFrame
	debugAbort        *Diagnostic
}

type runtimeResource struct {
	name      string
	source    *Source
	line      int
	column    int
	isClosed  func() bool
	closeFunc func() error
}

func (r *Runtime) dispatchLock() *sync.RWMutex {
	if r.sharedDispatchMu != nil {
		return r.sharedDispatchMu
	}
	return &r.dispatchMu
}

func (r *Runtime) registerDispatchEntry(slot, handler string, priority int64) bool {
	lock := r.dispatchLock()
	lock.Lock()
	defer lock.Unlock()
	if r.Dispatch == nil {
		r.Dispatch = make(map[string][]DispatchEntry)
	}
	entries := r.Dispatch[slot]
	for _, entry := range entries {
		if entry.Handler == handler {
			return false
		}
	}
	entries = append(entries, DispatchEntry{Handler: handler, Priority: priority})
	for i := len(entries) - 1; i > 0 && entries[i].Priority > entries[i-1].Priority; i-- {
		entries[i], entries[i-1] = entries[i-1], entries[i]
	}
	r.Dispatch[slot] = entries
	return true
}

func (r *Runtime) reorderDispatchEntry(slot, handler, before string) bool {
	lock := r.dispatchLock()
	lock.Lock()
	defer lock.Unlock()
	entries := r.Dispatch[slot]
	from, target := -1, -1
	for i, entry := range entries {
		if entry.Handler == handler {
			from = i
		}
		if entry.Handler == before {
			target = i
		}
	}
	if from < 0 || target < 0 || handler == before {
		return false
	}
	entry := entries[from]
	entries = append(entries[:from], entries[from+1:]...)
	if from < target {
		target--
	}
	entries = append(entries, DispatchEntry{})
	copy(entries[target+1:], entries[target:])
	entries[target] = entry
	r.Dispatch[slot] = entries
	return true
}

func (r *Runtime) firstDispatchHandler(slot string) (string, bool) {
	lock := r.dispatchLock()
	lock.RLock()
	defer lock.RUnlock()
	entries := r.Dispatch[slot]
	if len(entries) == 0 {
		return "", false
	}
	return entries[0].Handler, true
}

func (r *Runtime) dispatchStateForWorker() (*sync.RWMutex, map[string][]DispatchEntry) {
	lock := r.dispatchLock()
	lock.Lock()
	if r.Dispatch == nil {
		r.Dispatch = make(map[string][]DispatchEntry)
	}
	dispatch := r.Dispatch
	lock.Unlock()
	return lock, dispatch
}

func (r *Runtime) trackResource(e *Expr, name string, isClosed func() bool, closeFunc func() error) {
	if e == nil || isClosed == nil || closeFunc == nil {
		return
	}
	r.resourceMu.Lock()
	r.resources = append(r.resources, runtimeResource{name: name, source: e.Tok.Source, line: e.Tok.Line, column: e.Tok.Column, isClosed: isClosed, closeFunc: closeFunc})
	r.resourceMu.Unlock()
}

func (r *Runtime) closeResources(prior *Diagnostic) *Diagnostic {
	r.resourceMu.Lock()
	resources := append([]runtimeResource(nil), r.resources...)
	r.resources = nil
	r.resourceMu.Unlock()
	for i := len(resources) - 1; i >= 0; i-- {
		resource := resources[i]
		if resource.isClosed() {
			continue
		}
		if prior == nil {
			prior = Diag(CatResource, resource.source, resource.line, resource.column, "resource '%s' was not closed before its owner finished", resource.name)
		}
		_ = resource.closeFunc()
	}
	return prior
}

type RunBinding struct {
	Value   Value
	Mutable bool
}
type RunScope struct {
	Parent     *RunScope
	Values     map[string]RunBinding
	TypeParams map[string]*Type
	Defers     [][]*Stmt
	ReturnType *Type
}

func newRunScope(p *RunScope) *RunScope { return &RunScope{Parent: p, Values: map[string]RunBinding{}} }
func (s *RunScope) get(n string) (*RunBinding, bool) {
	for q := s; q != nil; q = q.Parent {
		if b, ok := q.Values[n]; ok {
			c := b
			return &c, true
		}
	}
	return nil, false
}

func (s *RunScope) typeParameters() map[string]*Type {
	params := map[string]*Type{}
	for current := s; current != nil; current = current.Parent {
		for name, typ := range current.TypeParams {
			if _, exists := params[name]; !exists {
				params[name] = typ
			}
		}
	}
	return params
}
func (s *RunScope) define(n string, v Value, m bool) error {
	if _, ok := s.Values[n]; ok {
		return fmt.Errorf("binding '%s' is already defined in this scope", n)
	}
	s.Values[n] = RunBinding{Value: v, Mutable: m}
	return nil
}
func NewRuntime(prog *Program, c *Checker, lim Limits, sb Sandbox) (*Runtime, *Diagnostic) {
	return NewRuntimeWithArgs(prog, c, lim, sb, nil)
}

func NewRuntimeWithArgs(prog *Program, c *Checker, lim Limits, sb Sandbox, args []string) (*Runtime, *Diagnostic) {
	if prog == nil || c == nil {
		return nil, Diag(CatArtifact, nil, 1, 1, "missing checked program for interpreter MIR")
	}
	mir, err := CompileMIR(prog, c, NativeTarget{OS: runtime.GOOS, Arch: runtime.GOARCH})
	if err != nil {
		return nil, Diag(CatArtifact, prog.Source, 1, 1, "cannot compile interpreter MIR: %v", err)
	}
	return newRuntimeFromMIR(mir, lim, sb, args)
}

func newRuntimeFromMIR(mir *ValidatedMIR, lim Limits, sb Sandbox, args []string) (*Runtime, *Diagnostic) {
	if mir == nil || mir.arena == nil {
		return nil, Diag(CatArtifact, nil, 1, 1, "cannot prepare interpreter from missing validated MIR")
	}
	if err := mir.arena.validateReferences(); err != nil {
		return nil, Diag(CatArtifact, nil, 1, 1, "cannot prepare interpreter from invalid validated MIR arena: %v", err)
	}
	var ctx context.Context
	var cancel context.CancelFunc
	if lim.MaxWallTimeMS == 0 {
		ctx, cancel = context.WithCancel(context.Background())
	} else {
		ctx, cancel = context.WithTimeout(context.Background(), time.Duration(lim.MaxWallTimeMS)*time.Millisecond)
	}
	sourceName := mir.arena.Source
	source := mir.sources[sourceName]
	if source == nil && sourceName != "" {
		source = &Source{Name: sourceName}
	}
	// Keep only source metadata on the compatibility shell. Runtime execution
	// evaluates the validated arena through indexed scalar adapters.
	program := &Program{Source: source}
	runtime := &Runtime{
		Prog: program, mir: mir, Args: append([]string(nil), args...), Global: newRunScope(nil),
		Lim: lim, Sandbox: sb, Ctx: &ExecContext{Ctx: ctx, Cancel: cancel, Lim: lim},
		Dispatch: map[string][]DispatchEntry{}, discordRates: newDiscordRateLimiter(),
		discordCache: newDiscordObjectCache(10_000, 30*time.Minute), discordAPIBaseURL: discordAPIBase,
		discordGateway: newDiscordGatewayState(),
	}
	return runtime, nil
}

// newASTOracleRuntime preserves the pre-MIR interpreter as a differential-test
// oracle. Production runtimes are created from ValidatedMIR instead.
func newASTOracleRuntime(prog *Program, c *Checker, lim Limits, sb Sandbox, args []string) (*Runtime, *Diagnostic) {
	var ctx context.Context
	var cancel context.CancelFunc
	if lim.MaxWallTimeMS == 0 {
		ctx, cancel = context.WithCancel(context.Background())
	} else {
		ctx, cancel = context.WithTimeout(context.Background(), time.Duration(lim.MaxWallTimeMS)*time.Millisecond)
	}
	r := &Runtime{Prog: prog, Checker: c, astOracle: true, Funcs: c.Env.Functions, Args: append([]string(nil), args...), Global: newRunScope(nil), Lim: lim, Sandbox: sb, Ctx: &ExecContext{Ctx: ctx, Cancel: cancel, Lim: lim}, Channels: nil, Threads: nil, Dispatch: map[string][]DispatchEntry{}, discordRates: newDiscordRateLimiter(), discordCache: newDiscordObjectCache(10_000, 30*time.Minute), discordAPIBaseURL: discordAPIBase, discordGateway: newDiscordGatewayState()}
	return r, nil
}
func (r *Runtime) fail(e *Expr, format string, args ...any) *Diagnostic {
	msg := fmt.Sprintf(format, args...)
	if e == nil {
		return Diag(CatRuntime, r.Prog.Source, 1, 1, "%s", msg)
	}
	return Diag(CatRuntime, e.Tok.Source, e.Tok.Line, e.Tok.Column, "%s", msg)
}
func (r *Runtime) printValue(e *Expr, v Value, newline bool) *Diagnostic {
	s := display(v)
	outputBytes := int64(len(s))
	if newline {
		outputBytes++
	}
	if outputBytes > r.Lim.MaxOutputBytes-r.Ctx.Output {
		return r.outputDiagnostic(e, CatResource, "output limit exceeded")
	}
	output := r.output
	if output == nil {
		output = os.Stdout
	}
	n, err := io.WriteString(output, s)
	if err != nil || n != len(s) {
		return r.outputFailure(e)
	}
	if newline {
		n, err = io.WriteString(output, "\n")
		if err != nil || n != 1 {
			return r.outputFailure(e)
		}
	}
	r.Ctx.Output += outputBytes
	return nil
}

func (r *Runtime) outputFailure(e *Expr) *Diagnostic {
	return r.outputDiagnostic(e, CatIO, "stream failure")
}

func (r *Runtime) outputDiagnostic(e *Expr, category Category, message string) *Diagnostic {
	if e == nil {
		return Diag(category, r.Prog.Source, 1, 1, "%s", message)
	}
	return Diag(category, e.Tok.Source, e.Tok.Line, e.Tok.Column, "%s", message)
}

type EvalCode int

const (
	evalNormal EvalCode = iota
	evalReturn
	evalBreak
	evalContinue
	evalError
)

type EvalResult struct {
	Code  EvalCode
	Value Value
	Diag  *Diagnostic
}

func normal() EvalResult                  { return EvalResult{Code: evalNormal, Value: nilVal()} }
func returned(v Value) EvalResult         { return EvalResult{Code: evalReturn, Value: v} }
func control(c EvalCode) EvalResult       { return EvalResult{Code: c, Value: nilVal()} }
func (r *Runtime) takePropagated() *Value { p := r.propagated; r.propagated = nil; return p }
func (r *Runtime) run() (result *Diagnostic) {
	if r.mir == nil && !r.astOracle {
		return Diag(CatArtifact, nil, 1, 1, "interpreter execution requires validated MIR")
	}
	defer func() {
		result = r.cleanup(result)
		r.Ctx.Cancel()
		if r.debugAbort != nil {
			result = nil
		}
	}()
	if r.mir != nil {
		return r.runValidatedMIR(false)
	}
	for _, s := range r.Prog.Statements {
		if r.debugger != nil && !r.debugStatement(r.Global, s) {
			return nil
		}
		if d := r.Ctx.step(s.Tok.Source, s.Tok.Line, s.Tok.Column); d != nil {
			return d
		}
		x := r.execStmt(r.Global, s)
		if r.debugAbort != nil && x.Diag == r.debugAbort {
			return nil
		}
		if d := r.Ctx.boundaryFailure(s.Tok.Source, s.Tok.Line, s.Tok.Column); d != nil {
			return d
		}
		if x.Diag != nil {
			return x.Diag
		}
		if x.Code != evalNormal {
			return Diag(CatRuntime, s.Tok.Source, s.Tok.Line, s.Tok.Column, "control flow escaped top level")
		}
	}
	// Top-level defer blocks must run when the program finishes, mirroring
	// the block-scoped defer semantics used inside functions.
	for i := len(r.Global.Defers) - 1; i >= 0; i-- {
		if x := r.execBlock(newRunScope(r.Global), r.Global.Defers[i]); x.Diag != nil {
			if x.Diag == r.debugAbort {
				return nil
			}
			return x.Diag
		}
	}
	if len(r.Prog.Statements) == 0 {
		if f := r.Funcs["main"]; f != nil {
			v, d := r.evalCall(r.Global, &Expr{Kind: ExCall, Name: "main", Tok: f.Tok})
			if d != nil {
				if d == r.debugAbort {
					return nil
				}
				return d
			}
			if d := r.Ctx.boundaryFailure(f.Tok.Source, f.Tok.Line, f.Tok.Column); d != nil {
				return d
			}
			if v.Kind == VResult && !v.OK {
				return r.fail(nil, "main returned error: %s", display(*v.Inner))
			}
		}
	}
	return nil
}

func (r *Runtime) runValidatedMIR(repl bool) *Diagnostic {
	writer := r.output
	if writer == nil {
		writer = os.Stdout
	}
	result, err := executeMIRRuntime(r.mir, r.Lim, r.mir.sources, r.Sandbox, r.Args, r.Ctx, writer, repl, r.debugger, r.kirScope, r)
	if err != nil {
		if r.debugAbort != nil {
			return nil
		}
		return Diag(CatArtifact, r.Prog.Source, 1, 1, "cannot execute validated MIR directly: %v", err)
	}
	r.Ctx = result.Context
	if result.Global != nil {
		r.kirScope = result.Global
		bindings := result.Global.bindings()
		r.Global.Values = make(map[string]RunBinding, len(bindings))
		for _, binding := range bindings {
			if binding != nil && binding.meta != nil {
				r.Global.Values[binding.meta.Name] = RunBinding{Value: cloneValue(binding.value), Mutable: binding.meta.Mutable}
			}
		}
	}
	if result.DebugStopped {
		r.debugAbort = Diag(CatCLI, r.Prog.Source, 1, 1, "execution stopped by debugger")
		return nil
	}
	return result.Diagnostic
}
func (r *Runtime) cleanup(prior *Diagnostic) *Diagnostic {
	r.shutdownOnce.Do(func() {
		for _, t := range r.Threads {
			t.Cancel()
		}
		for _, c := range r.Channels {
			c.close()
		}
		deadline := time.NewTimer(time.Duration(r.Lim.ShutdownMS) * time.Millisecond)
		defer deadline.Stop()
		for _, t := range r.Threads {
			t.mu.Lock()
			joined := t.Joined
			workerDiag := t.Diag
			t.mu.Unlock()
			if prior == nil && workerDiag != nil && workerDiag.Category == CatResource {
				prior = workerDiag
			}
			if joined {
				continue
			}
			select {
			case <-t.Done:
				t.mu.Lock()
				t.Joined = true
				workerDiag := t.Diag
				t.mu.Unlock()
				if prior == nil && workerDiag != nil && workerDiag.Category == CatResource {
					prior = workerDiag
				}
			case <-deadline.C:
				if prior == nil {
					prior = Diag(CatResource, r.Prog.Source, 1, 1, "worker shutdown exceeded configured deadline")
				}
			}
		}
	})
	return r.closeResources(prior)
}
func (r *Runtime) execBlock(sc *RunScope, body []*Stmt) (out EvalResult) {
	out = normal()
	for _, s := range body {
		if r.debugger != nil && !r.debugStatement(sc, s) {
			out = EvalResult{Code: evalError, Diag: r.debugAbort}
			break
		}
		if d := r.Ctx.step(s.Tok.Source, s.Tok.Line, s.Tok.Column); d != nil {
			out = EvalResult{Code: evalError, Diag: d}
			break
		}
		x := r.execStmt(sc, s)
		if x.Code != evalNormal {
			out = x
			break
		}
	}
	for i := len(sc.Defers) - 1; i >= 0; i-- {
		x := r.execBlock(newRunScope(sc), sc.Defers[i])
		if x.Diag != nil && out.Diag == nil {
			out = EvalResult{Code: evalError, Diag: x.Diag}
		}
	}
	return out
}
func (r *Runtime) execStmt(sc *RunScope, s *Stmt) EvalResult {
	switch s.Kind {
	case StLet, StConst:
		v, d := r.evalExpr(sc, s.Init)
		if p := r.takePropagated(); p != nil {
			return returned(*p)
		}
		if d != nil {
			return EvalResult{Code: evalError, Diag: d}
		}
		if err := sc.define(s.Name, v, s.Mutable); err != nil {
			return EvalResult{Code: evalError, Diag: r.fail(nil, "%s", err.Error())}
		}
		return normal()
	case StExpr:
		v, d := r.evalExpr(sc, s.Expr)
		_ = v
		if p := r.takePropagated(); p != nil {
			return returned(*p)
		}
		if d != nil {
			return EvalResult{Code: evalError, Diag: d}
		}
		return normal()
	case StAssign:
		if s.Target.Kind != ExVar {
			return EvalResult{Code: evalError, Diag: r.fail(s.Target, "assignment target must be a binding")}
		}
		b, ok := sc.get(s.Target.Name)
		if !ok {
			return EvalResult{Code: evalError, Diag: r.fail(s.Target, "unknown binding '%s'", s.Target.Name)}
		}
		if !b.Mutable {
			return EvalResult{Code: evalError, Diag: r.fail(s.Target, "immutable binding '%s' cannot be assigned", s.Target.Name)}
		}
		v, d := r.evalExpr(sc, s.Value)
		if p := r.takePropagated(); p != nil {
			return returned(*p)
		}
		if d != nil {
			return EvalResult{Code: evalError, Diag: d}
		}

		for q := sc; q != nil; q = q.Parent {
			if old, ok := q.Values[s.Target.Name]; ok {
				old.Value = v
				q.Values[s.Target.Name] = old
				break
			}
		}
		return normal()
	case StIf:
		c, d := r.evalExpr(sc, s.Cond)
		if p := r.takePropagated(); p != nil {
			return returned(*p)
		}
		if d != nil {
			return EvalResult{Code: evalError, Diag: d}
		}
		if c.Kind != VBool {
			return EvalResult{Code: evalError, Diag: r.fail(s.Cond, "condition must be Bool")}
		}
		if c.Bool {
			return r.execBlock(newRunScope(sc), s.Then)
		}
		return r.execBlock(newRunScope(sc), s.Else)
	case StWhile:
		firstCondition := true
		for {
			if !firstCondition && r.debugger != nil && !r.debugStatement(sc, s) {
				return EvalResult{Code: evalError, Diag: r.debugAbort}
			}
			firstCondition = false
			if d := r.Ctx.step(s.Tok.Source, s.Tok.Line, s.Tok.Column); d != nil {
				return EvalResult{Code: evalError, Diag: d}
			}
			c, d := r.evalExpr(sc, s.Cond)
			if p := r.takePropagated(); p != nil {
				return returned(*p)
			}
			if d != nil {
				return EvalResult{Code: evalError, Diag: d}
			}
			if c.Kind != VBool {
				return EvalResult{Code: evalError, Diag: r.fail(s.Cond, "condition must be Bool")}
			}
			if !c.Bool {
				break
			}
			x := r.execBlock(newRunScope(sc), s.Body)
			if x.Diag != nil {
				return x
			}
			if x.Code == evalReturn {
				return x
			}
			if x.Code == evalBreak {
				break
			}
			if x.Code == evalContinue {
				continue
			}
		}
		return normal()
	case StFor:
		iter, d := r.evalExpr(sc, s.Iter)
		if p := r.takePropagated(); p != nil {
			return returned(*p)
		}
		if d != nil {
			return EvalResult{Code: evalError, Diag: d}
		}
		var items []Value
		switch iter.Kind {
		case VArray:
			items = arrayValues(iter)
		case VSet:
			items = iter.Set
		case VString:
			for _, rr := range iter.S {
				items = append(items, stringVal(string(rr)))
			}
		case VBytes:
			for _, bb := range iter.Bytes {
				items = append(items, intVal(int64(bb)))
			}
		default:
			return EvalResult{Code: evalError, Diag: r.fail(s.Iter, "for expects Array, Set, String, or Bytes")}
		}
		for index, item := range items {
			is := newRunScope(sc)
			if err := is.define(s.Name, cloneValue(item), false); err != nil {
				return EvalResult{Code: evalError, Diag: r.fail(s.Iter, "%s", err.Error())}
			}
			if index > 0 && r.debugger != nil && !r.debugStatement(is, s) {
				return EvalResult{Code: evalError, Diag: r.debugAbort}
			}
			x := r.execBlock(is, s.Body)
			if x.Diag != nil || x.Code == evalReturn {
				return x
			}
			if x.Code == evalBreak {
				break
			}
		}
		return normal()
	case StDefer:
		sc.Defers = append(sc.Defers, s.Body)
		return normal()
	case StUnsafe:
		return r.execBlock(newRunScope(sc), s.Body)
	case StReturn:
		v := nilVal()
		var d *Diagnostic
		if s.Return != nil {
			v, d = r.evalExpr(sc, s.Return)
		}
		if p := r.takePropagated(); p != nil {
			return returned(*p)
		}
		if d != nil {
			return EvalResult{Code: evalError, Diag: d}
		}
		if s.Return != nil && s.Return.Kind == ExPropagate && sc.ReturnType != nil {
			if sc.ReturnType.Kind == TyOption {

				return returned(optVal(true, v))
			}
			if sc.ReturnType.Kind == TyResult {
				return returned(resVal(true, v))
			}
		}
		return returned(v)
	case StBreak:
		return control(evalBreak)
	case StContinue:
		return control(evalContinue)
	case StMatch:
		v, d := r.evalExpr(sc, s.Scrutinee)
		if p := r.takePropagated(); p != nil {
			return returned(*p)
		}
		if d != nil {
			return EvalResult{Code: evalError, Diag: d}
		}
		for _, a := range s.Arms {
			if ok := matchPattern(v, a.Pattern); ok {
				as := newRunScope(sc)
				if a.Pattern.Binding != "" {
					var x Value
					if a.Pattern.Kind == PatOption {
						x = *v.Inner
					} else if a.Pattern.Kind == PatResult {
						x = *v.Inner
					}
					_ = as.define(a.Pattern.Binding, x, false)
				}
				return r.execBlock(as, a.Body)
			}
		}
		return EvalResult{Code: evalError, Diag: r.fail(s.Scrutinee, "no match arm matched")}
	}
	return normal()
}
func matchPattern(v Value, p Pattern) bool {
	switch p.Kind {
	case PatWildcard:
		return true
	case PatNil:
		return v.Kind == VNil |…14723 tokens truncated…al(err.Error())), nil
		}
		return resVal(true, Value{Kind: VJSON, S: value}), nil
	case "process_info":
		value, err := processInfoJSON(r.Ctx.Ctx, a[0].I)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, Value{Kind: VJSON, S: value}), nil
	case "geocode_ip":
		value, err := geocodeIPJSON(r.Ctx, a[0].S, r.Lim.MaxSourceBytes)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, Value{Kind: VJSON, S: value}), nil
	case "screen_display_count":
		value, err := platform.ScreenDisplayCount()
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, intVal(int64(value))), nil
	case "screen_display_bounds":
		value, err := platform.ScreenDisplayBoundsJSON(a[0].I)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, Value{Kind: VJSON, S: value}), nil
	case "screen_capture":
		value, err := platform.CaptureScreenPNG(a[0].I, a[1].I, a[2].I, a[3].I, r.Lim.MaxOutputBytes)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, bytesVal(value)), nil
	case "screen_capture_display":
		value, err := platform.CaptureScreenDisplayPNG(a[0].I, r.Lim.MaxOutputBytes)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, bytesVal(value)), nil
	case "camera_capture":
		value, err := platform.CaptureCamera(r.Ctx.Ctx, a[0].S, a[1].I, a[2].I, r.Lim.MaxOutputBytes)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, bytesVal(value)), nil
	case "win_input_read":
		value, err := windowsInputRead(a[0].S, a[1].I)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, Value{Kind: VJSON, S: value}), nil
	case "shared_new":
		return Value{Kind: VShared, Shared: &SharedCell{value: cloneValue(a[0])}}, nil
	case "shared_read":
		if a[0].Shared == nil {
			return bad("invalid shared cell")
		}
		a[0].Shared.mu.RLock()
		value := cloneValue(a[0].Shared.value)
		a[0].Shared.mu.RUnlock()
		return value, nil
	case "shared_write":
		if a[0].Shared == nil {
			return bad("invalid shared cell")
		}
		a[0].Shared.mu.Lock()
		a[0].Shared.value = cloneValue(a[1])
		a[0].Shared.mu.Unlock()
		return nilVal(), nil
	case "shared_swap":
		if a[0].Shared == nil {
			return bad("invalid shared cell")
		}
		a[0].Shared.mu.Lock()
		old := cloneValue(a[0].Shared.value)
		a[0].Shared.value = cloneValue(a[1])
		a[0].Shared.mu.Unlock()
		return old, nil
	case "task_group":
		return Value{Kind: VTaskGroup, Group: &TaskGroup{}}, nil
	case "task_spawn":
		if a[0].Group == nil {
			return bad("invalid task group")
		}
		a[0].Group.mu.Lock()
		cancelled := a[0].Group.cancelled
		a[0].Group.mu.Unlock()
		if cancelled {
			return nilVal(), r.fail(e, "task group is cancelled")
		}
		thread, d := r.spawn(e, a[1].S)
		if d != nil {
			return nilVal(), d
		}
		a[0].Group.mu.Lock()
		a[0].Group.threads = append(a[0].Group.threads, thread.Th)
		a[0].Group.mu.Unlock()
		return thread, nil
	case "task_group_cancel":
		if a[0].Group == nil {
			return bad("invalid task group")
		}
		a[0].Group.mu.Lock()
		a[0].Group.cancelled = true
		for _, thread := range a[0].Group.threads {
			thread.Cancel()
		}
		a[0].Group.mu.Unlock()
		return nilVal(), nil
	case "task_group_wait":
		if a[0].Group == nil {
			return bad("invalid task group")
		}
		a[0].Group.mu.Lock()
		threads := append([]*Thread(nil), a[0].Group.threads...)
		a[0].Group.mu.Unlock()
		for _, thread := range threads {
			if _, d := r.join(e, thread); d != nil {
				a[0].Group.mu.Lock()
				a[0].Group.cancelled = true
				for _, sibling := range threads {
					if sibling != thread {
						sibling.Cancel()
					}
				}
				a[0].Group.mu.Unlock()
				for _, sibling := range threads {
					if sibling != thread {
						<-sibling.Done
					}
				}
				return resVal(false, stringVal(d.Message)), nil
			}
		}
		a[0].Group.mu.Lock()
		cancelled := a[0].Group.cancelled
		a[0].Group.mu.Unlock()
		if cancelled {
			return resVal(false, stringVal("task group cancelled")), nil
		}
		return resVal(true, nilVal()), nil
	case "actor_channel", "actor_channel_with_capacity":
		capacity := minInt(r.Lim.MaxChannelCapacity, 64)
		if b.Name == "actor_channel_with_capacity" {
			if a[0].I < 1 || a[0].I > int64(r.Lim.MaxChannelCapacity) {
				return bad("actor mailbox capacity is outside configured limits")
			}
			capacity = int(a[0].I)
		}
		mailbox := newChannel(capacity)
		r.Channels = append(r.Channels, mailbox)
		return Value{Kind: VActor, Actor: &Actor{Mailbox: mailbox}}, nil
	case "actor_send":
		if a[0].Actor == nil || a[0].Actor.Mailbox == nil {
			return bad("invalid actor")
		}
		if !copyableValue(a[1], 0) {
			return bad("actor send requires a recursively Copy value")
		}
		if a[0].Actor.Mailbox.isClosed() {
			return bad("closed actor mailbox")
		}
		select {
		case a[0].Actor.Mailbox.Data <- cloneValue(a[1]):
			return nilVal(), nil
		case <-a[0].Actor.Mailbox.Done:
			return bad("closed actor mailbox")
		case <-r.Ctx.Ctx.Done():
			return nilVal(), Diag(CatRuntime, e.Tok.Source, e.Tok.Line, e.Tok.Column, "actor send cancelled")
		}
	case "actor_try_receive":
		if a[0].Actor == nil || a[0].Actor.Mailbox == nil {
			return bad("invalid actor")
		}
		select {
		case v := <-a[0].Actor.Mailbox.Data:
			return resVal(true, v), nil
		case <-a[0].Actor.Mailbox.Done:
			return resVal(false, stringVal("closed")), nil
		default:
			return resVal(false, stringVal("empty")), nil
		}
	case "actor_receive_timeout":
		if a[1].I < 0 {
			return bad("timeout duration cannot be negative")
		}
		if a[0].Actor == nil || a[0].Actor.Mailbox == nil {
			return bad("invalid actor")
		}
		timer := time.NewTimer(time.Duration(a[1].I) * time.Millisecond)
		defer timer.Stop()
		select {
		case v := <-a[0].Actor.Mailbox.Data:
			return v, nil
		case <-a[0].Actor.Mailbox.Done:
			return nilVal(), badDiag(e, "closed actor mailbox")
		case <-timer.C:
			return nilVal(), badDiag(e, "actor receive timed out")
		}
	case "actor_close":
		if a[0].Actor != nil && a[0].Actor.Mailbox != nil {
			a[0].Actor.Mailbox.close()
		}
		return nilVal(), nil
	case "thread_channel":
		ch := newChannel(minInt(r.Lim.MaxChannelCapacity, 64))
		r.Channels = append(r.Channels, ch)
		return Value{Kind: VChannel, Ch: ch}, nil
	case "thread_channel_with_capacity":
		n := a[0].I
		if n < 1 || n > int64(r.Lim.MaxChannelCapacity) {
			return bad("channel capacity is outside configured limits")
		}
		ch := newChannel(int(n))
		r.Channels = append(r.Channels, ch)
		return Value{Kind: VChannel, Ch: ch}, nil
	case "thread_spawn":
		return r.spawn(e, a[0].S)
	case "thread_send":
		if !copyableValue(a[1], 0) {
			return bad("thread send requires a recursively Copy value")
		}
		if a[0].Ch.isClosed() {
			return bad("closed channel")
		}
		select {
		case a[0].Ch.Data <- cloneValue(a[1]):
			return nilVal(), nil
		case <-a[0].Ch.Done:
			return bad("closed channel")
		case <-r.Ctx.Ctx.Done():
			return nilVal(), Diag(CatRuntime, e.Tok.Source, e.Tok.Line, e.Tok.Column, "send cancelled")
		}
	case "thread_try_send":
		if !copyableValue(a[1], 0) {
			return bad("thread send requires a recursively Copy value")
		}
		if a[0].Ch.isClosed() {
			return resVal(false, stringVal("closed")), nil
		}
		select {
		case a[0].Ch.Data <- cloneValue(a[1]):
			return resVal(true, nilVal()), nil
		default:
			return resVal(false, stringVal("full")), nil
		}
	case "thread_send_timeout":
		if a[2].I < 0 {
			return bad("timeout duration cannot be negative")
		}
		if !copyableValue(a[1], 0) {
			return bad("thread send requires a recursively Copy value")
		}
		timer := time.NewTimer(time.Duration(a[2].I) * time.Millisecond)
		defer timer.Stop()
		select {
		case a[0].Ch.Data <- cloneValue(a[1]):
			return resVal(true, nilVal()), nil
		case <-a[0].Ch.Done:
			return resVal(false, stringVal("closed")), nil
		case <-timer.C:
			return resVal(false, stringVal("timeout")), nil
		}
	case "thread_receive":
		select {
		case v := <-a[0].Ch.Data:
			return v, nil
		case <-a[0].Ch.Done:
			return nilVal(), badDiag(e, "closed channel")
		case <-r.Ctx.Ctx.Done():
			return nilVal(), badDiag(e, "receive cancelled")
		}
	case "thread_try_receive":
		select {
		case v := <-a[0].Ch.Data:
			return resVal(true, v), nil
		case <-a[0].Ch.Done:
			return resVal(false, stringVal("closed")), nil
		default:
			return resVal(false, stringVal("empty")), nil
		}
	case "thread_receive_timeout":
		if a[1].I < 0 {
			return bad("timeout duration cannot be negative")
		}
		timer := time.NewTimer(time.Duration(a[1].I) * time.Millisecond)
		defer timer.Stop()
		select {
		case v := <-a[0].Ch.Data:
			return v, nil
		case <-a[0].Ch.Done:
			return nilVal(), badDiag(e, "closed channel")
		case <-timer.C:
			return nilVal(), badDiag(e, "channel receive timed out")
		}
	case "thread_join":
		return r.join(e, a[0].Th)
	case "await":
		return r.join(e, a[0].Th)
	case "thread_join_timeout":
		if a[1].I < 0 {
			return bad("timeout duration cannot be negative")
		}
		return r.joinTimeout(e, a[0].Th, a[1].I)
	case "await_timeout":
		return r.joinTimeout(e, a[0].Th, a[1].I)
	case "thread_cancel":
		a[0].Th.Cancel()
		return nilVal(), nil
	case "thread_close":
		a[0].Ch.close()
		return nilVal(), nil
	case "yield_now":
		runtime.Gosched()
		return nilVal(), nil
	case "sleep_ms":
		if a[0].I < 0 {
			return bad("sleep duration cannot be negative")
		}
		timer := time.NewTimer(time.Duration(a[0].I) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-timer.C:
			return resVal(true, nilVal()), nil
		case <-r.Ctx.Ctx.Done():
			return resVal(false, stringVal("sleep cancelled")), nil
		}
	case "fs_read_text":
		return r.readText(a[0].S)
	case "fs_write_text":
		if !validUTF8([]byte(a[1].S)) {
			return resVal(false, stringVal("invalid UTF-8")), nil
		}
		if err := r.Sandbox.Write(a[0].S, []byte(a[1].S)); err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, nilVal()), nil
	case "fs_read_bytes":
		v, err := r.readFileLimited(a[0].S)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, bytesVal(v)), nil
	case "fs_write_bytes":
		if err := r.Sandbox.Write(a[0].S, a[1].Bytes); err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, nilVal()), nil
	case "fs_exists":
		ok, err := r.Sandbox.Exists(a[0].S)
		if err != nil {
			return bad(err.Error())
		}
		return boolVal(ok), nil
	case "env_get":
		if strings.IndexByte(a[0].S, 0) >= 0 {
			return bad("environment name cannot contain NUL")
		}
		v, ok := os.LookupEnv(a[0].S)
		if !ok {
			return optVal(false, nilVal()), nil
		}
		if !validUTF8([]byte(v)) {
			return bad("environment value is not valid UTF-8")
		}
		return optVal(true, stringVal(v)), nil
	case "crypto_sha256":
		h := sha256.Sum256(a[0].Bytes)
		return bytesVal(h[:]), nil
	case "crypto_hmac_sha256":
		mac := hmac.New(sha256.New, a[0].Bytes)
		mac.Write(a[1].Bytes)
		return bytesVal(mac.Sum(nil)), nil
	case "crypto_random_bytes":
		n := int(a[0].I)
		if n <= 0 || n > 1024 {
			return resVal(false, stringVal("random bytes length must be between 1 and 1024")), nil
		}
		buf := make([]byte, n)
		if _, err := rand.Read(buf); err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, bytesVal(buf)), nil
	case "crypto_sha512", "crypto_sha384", "crypto_sha1", "crypto_md5":
		digest, err := cryptoHash(b.Name, a[0].Bytes)
		if err != nil {
			return bad(err.Error())
		}
		return bytesVal(digest), nil
	case "crypto_aes_gcm_encrypt":
		out, err := cryptoAESGCMEncrypt(a[0].Bytes, a[1].Bytes, a[2].Bytes)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, bytesVal(out)), nil
	case "crypto_aes_gcm_decrypt":
		out, err := cryptoAESGCMDecrypt(a[0].Bytes, a[1].Bytes, a[2].Bytes)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, bytesVal(out)), nil
	case "crypto_pbkdf2_sha256":
		out, err := cryptoPBKDF2SHA256(a[0].Bytes, a[1].Bytes, int(a[2].I), int(a[3].I))
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, bytesVal(out)), nil
	case "crypto_hkdf_sha256":
		out, err := cryptoHKDFSHA256(a[0].Bytes, a[1].Bytes, a[2].Bytes, int(a[3].I))
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, bytesVal(out)), nil
	case "crypto_constant_time_equal":
		return boolVal(cryptoConstantTimeEqual(a[0].Bytes, a[1].Bytes)), nil
	case "crypto_xor":
		out, err := cryptoXOR(a[0].Bytes, a[1].Bytes)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, bytesVal(out)), nil
	case "base64url_encode":
		return stringVal(base64URLEncode(a[0].Bytes)), nil
	case "base64url_decode":
		out, err := base64URLDecode(a[0].S)
		if err != nil {
			return resVal(false, stringVal("invalid base64url input")), nil
		}
		return resVal(true, bytesVal(out)), nil
	case "string_slice":
		return r.stringSlice(a), nil
	case "array_slice_range":
		return r.arraySliceRange(a), nil
	case "string_format":
		return stringVal(formatTemplate(a[0].S, arrayValues(a[1]))), nil
	case "array_indices":
		idx := make([]Value, arrayLength(a[0]))
		for i := range idx {
			idx[i] = intVal(int64(i))
		}
		return arrVal(idx), nil
	case "array_zip":
		left, right := arrayValues(a[0]), arrayValues(a[1])
		n := len(left)
		if len(right) < n {
			n = len(right)
		}
		pairs := make([]Value, n)
		for i := 0; i < n; i++ {
			pairs[i] = arrVal([]Value{left[i], right[i]})
		}
		return arrVal(pairs), nil
	case "fs_read_dir":
		entries, err := r.Sandbox.ReadDir(a[0].S)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		names := make([]Value, len(entries))
		for i, e := range entries {
			names[i] = stringVal(e.Name())
		}
		return resVal(true, arrVal(names)), nil
	case "fs_create_dir":
		err := r.Sandbox.Mkdir(a[0].S, 0755)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, nilVal()), nil
	case "fs_create_dir_all":
		err := r.Sandbox.MkdirAll(a[0].S, 0755)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, nilVal()), nil
	case "fs_remove_file":
		err := r.Sandbox.Remove(a[0].S)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, nilVal()), nil
	case "fs_remove_dir_all":
		err := r.Sandbox.RemoveAll(a[0].S)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, nilVal()), nil
	case "fs_copy_file":
		src, dst := a[0].S, a[1].S
		if err := r.Sandbox.CopyFile(src, dst); err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, nilVal()), nil
	case "fs_move_file":
		src, dst := a[0].S, a[1].S
		if err := r.Sandbox.Rename(src, dst); err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, nilVal()), nil
	case "fs_is_file":
		info, err := r.Sandbox.Stat(a[0].S)
		if err != nil {
			return boolVal(false), nil
		}
		return boolVal(!info.IsDir()), nil
	case "fs_is_dir":
		info, err := r.Sandbox.Stat(a[0].S)
		if err != nil {
			return boolVal(false), nil
		}
		return boolVal(info.IsDir()), nil
	case "fs_file_size":
		info, err := r.Sandbox.Stat(a[0].S)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, intVal(info.Size())), nil
	case "fs_file_modified_time":
		info, err := r.Sandbox.Stat(a[0].S)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, intVal(info.ModTime().Unix())), nil
	case "fs_join_path":
		base := a[0].S
		parts := arrayValues(a[1])
		partStrs := make([]string, len(parts))
		for i, p := range parts {
			partStrs[i] = p.S
		}
		return stringVal(filepath.Join(append([]string{base}, partStrs...)...)), nil
	case "fs_absolute_path":
		sandbox := r.Sandbox
		if sandbox.Restricted {
			root, err := filepath.Abs(sandbox.Root)
			if err != nil {
				return resVal(false, stringVal(err.Error())), nil
			}
			sandbox.Root = root
		}
		abs, err := sandbox.Resolve(a[0].S, false)
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, stringVal(abs)), nil
	case "fs_temp_dir":
		if r.Sandbox.Restricted {
			if err := r.Sandbox.MkdirAll("tmp", 0o700); err != nil {
				return nilVal(), r.fail(e, "%s", err.Error())
			}
			return stringVal("tmp"), nil
		}
		return stringVal(os.TempDir()), nil
	case "fs_temp_file":
		if r.Sandbox.Restricted {
			name, err := r.Sandbox.restrictedTempFile(a[0].S)
			if err != nil {
				return resVal(false, stringVal(err.Error())), nil
			}
			return resVal(true, stringVal(name)), nil
		}
		f, err := os.CreateTemp("", a[0].S+"-*")
		if err != nil {
			return resVal(false, stringVal(err.Error())), nil
		}
		name := f.Name()
		if err := f.Close(); err != nil {
			_ = os.Remove(name)
			return resVal(false, stringVal(err.Error())), nil
		}
		return resVal(true, stringVal(name)), nil
	case "async_sleep_ms":
		time.Sleep(time.Duration(a[0].I) * time.Millisecond)
		return nilVal(), nil
	case "async_set_timeout":
		// Simplified: just sleep and return timer ID
		timerID := r.nextTimerID
		r.nextTimerID++
		go func() {
			time.Sleep(time.Duration(a[1].I) * time.Millisecond)
		}()
		return intVal(timerID), nil
	case "async_set_interval":
		timerID := r.nextTimerID
		r.nextTimerID++
		go func() {
			ticker := time.NewTicker(time.Duration(a[1].I) * time.Millisecond)
			defer ticker.Stop()
			for range ticker.C {
				// Would call callback in full implementation
			}
		}()
		return intVal(timerID), nil
	case "async_clear_timer":
		// Simplified: no-op for now
		return nilVal(), nil
	case "async_run":
		// Execute async task synchronously for now
		return nilVal(), nil
	case "async_spawn":
		return intVal(1), nil
	case "async_wait_all":
		return arrVal([]Value{}), nil
	case "async_wait_any":
		return intVal(0), nil
	case "async_yield":
		runtime.Gosched()
		return nilVal(), nil
	case "string_repeat":
		n := a[1].I
		if n < 0 || n > 1_000_000 {
			return resVal(false, stringVal("repeat count out of range")), nil
		}
		if int64(len(a[0].S))*n > int64(r.Lim.MaxStringBytes) {
			return resVal(false, stringVal("repeated string exceeds limit")), nil
		}
		return resVal(true, stringVal(strings.Repeat(a[0].S, int(n)))), nil
	case "string_index_of":
		idx := strings.Index(a[0].S, a[1].S)
		if idx < 0 {
			return optVal(false, nilVal()), nil
		}
		return optVal(true, intVal(int64(utf8.RuneCountInString(a[0].S[:idx])))), nil
	case "string_pad_start", "string_pad_end":
		width := a[1].I
		fill := a[2].S
		if width < 0 || width > 1_000_000 {
			return resVal(false, stringVal("pad width out of range")), nil
		}
		if fill == "" {
			return resVal(false, stringVal("pad fill must not be empty")), nil
		}
		cur := int64(utf8.RuneCountInString(a[0].S))
		if cur >= width {
			return resVal(true, stringVal(a[0].S)), nil
		}
		need := int(width - cur)
		fillRunes := []rune(fill)
		pad := make([]rune, 0, need)
		for len(pad) < need {
			pad = append(pad, fillRunes...)
		}
		pad = pad[:need]
		if b.Name == "string_pad_start" {
			return resVal(true, stringVal(string(pad)+a[0].S)), nil
		}
		return resVal(true, stringVal(a[0].S+string(pad))), nil
	case "string_lines":
		parts := strings.Split(a[0].S, "\n")
		vs := make([]Value, len(parts))
		for i, x := range parts {
			vs[i] = stringVal(x)
		}
		return arrVal(vs), nil
	case "string_chars":
		runes := []rune(a[0].S)
		vs := make([]Value, len(runes))
		for i, x := range runes {
			vs[i] = stringVal(string(x))
		}
		return arrVal(vs), nil
	case "string_to_upper":
		return stringVal(strings.ToUpper(a[0].S)), nil
	case "string_to_lower":
		return stringVal(strings.ToLower(a[0].S)), nil
	case "array_sort":
		v := append([]Value{}, arrayValues(a[0])...)
		sort.SliceStable(v, func(i, j int) bool { return lessValue(v[i], v[j]) })
		return arrVal(v), nil
	case "array_index_of":
		for i, x := range arrayValues(a[0]) {
			if equalValue(x, a[1]) {
				return optVal(true, intVal(int64(i))), nil
			}
		}
		return optVal(false, nilVal()), nil
	case "array_sum":
		var total int64
		for _, x := range arrayValues(a[0]) {
			sum, ok := addI(total, x.I)
			if !ok {
				return bad("array_sum overflow")
			}
			total = sum
		}
		return intVal(total), nil
	case "array_min", "array_max":
		items := arrayValues(a[0])
		if len(items) == 0 {
			return optVal(false, nilVal()), nil
		}
		best := items[0].I
		for _, x := range items[1:] {
			if (b.Name == "array_min" && x.I < best) || (b.Name == "array_max" && x.I > best) {
				best = x.I
			}
		}
		return optVal(true, intVal(best)), nil
	case "array_take", "array_drop":
		n := a[1].I
		if n < 0 || n > int64(arrayLength(a[0])) {
			return bad("array_take/array_drop count out of range")
		}
		items := arrayValues(a[0])
		if b.Name == "array_take" {
			return arrVal(append([]Value{}, items[:n]...)), nil
		}
		return arrVal(append([]Value{}, items[n:]...)), nil
	case "map_contains_key":
		for _, x := range a[0].Map {
			if equalValue(x.Key, a[1]) {
				return boolVal(true), nil
			}
		}
		return boolVal(false), nil
	case "map_values":
		vs := make([]Value, len(a[0].Map))
		for i, x := range a[0].Map {
			vs[i] = x.Value
		}
		return arrVal(vs), nil
	case "map_remove":
		out := make([]MapEntry, 0, len(a[0].Map))
		for _, x := range a[0].Map {
			if !equalValue(x.Key, a[1]) {
				out = append(out, x)
			}
		}
		return Value{Kind: VMap, Map: out}, nil
	case "set_remove":
		out := make([]Value, 0, len(a[0].Set))
		for _, x := range a[0].Set {
			if !equalValue(x, a[1]) {
				out = append(out, x)
			}
		}
		return Value{Kind: VSet, Set: out}, nil
	case "set_to_array":
		return arrVal(append([]Value{}, a[0].Set...)), nil
	case "tan":
		z := numericFloat(a[0])
		q := math.Tan(z)
		if !isFinite(q) {
			return bad("tan result must be finite")
		}
		return floatVal(q), nil
	case "atan":
		return floatVal(math.Atan(numericFloat(a[0]))), nil
	case "atan2":
		return floatVal(math.Atan2(numericFloat(a[0]), numericFloat(a[1]))), nil
	case "exp":
		q := expFinite(numericFloat(a[0]))
		if !isFinite(q) {
			return bad("exp result must be finite")
		}
		return floatVal(q), nil
	case "log10":
		z := numericFloat(a[0])
		if z <= 0 {
			return bad("log10 domain error")
		}
		if z < 0x1p-1022 {
			return floatVal(logPositive(z) * (1 / math.Ln10)), nil
		}
		return floatVal(math.Log10(z)), nil
	case "log2":
		z := numericFloat(a[0])
		if z <= 0 {
			return bad("log2 domain error")
		}
		return floatVal(math.Log2(z)), nil
	case "trunc":
		z := numericFloat(a[0])
		if !isFinite(z) {
			return bad("trunc requires a finite value")
		}
		return intVal(int64(math.Trunc(z))), nil
	case "sign":
		if a[0].Kind == VInt {
			if a[0].I > 0 {
				return intVal(1), nil
			}
			if a[0].I < 0 {
				return intVal(-1), nil
			}
			return intVal(0), nil
		}
		z := numericFloat(a[0])
		if z > 0 {
			return intVal(1), nil
		}
		if z < 0 {
			return intVal(-1), nil
		}
		return intVal(0), nil
	case "clamp":
		if a[0].Kind == VInt {
			lo, hi := a[1].I, a[2].I
			if lo > hi {
				return bad("clamp lower bound exceeds upper bound")
			}
			v := a[0].I
			if v < lo {
				v = lo
			}
			if v > hi {
				v = hi
			}
			return intVal(v), nil
		}
		lo, hi := numericFloat(a[1]), numericFloat(a[2])
		if lo > hi {
			return bad("clamp lower bound exceeds upper bound")
		}
		v := numericFloat(a[0])
		if v < lo {
			v = lo
		}
		if v > hi {
			v = hi
		}
		return floatVal(v), nil
	}
	return bad("unknown builtin")
}

const maxJSONNestingDepth = 256

// jsonExceedsNestingDepth scans only enough JSON structure to cap parser
// recursion before the decoder runs. The caller still performs full syntax
// validation; this scan only ignores brackets inside quoted strings and
// escaped quotes.
func jsonExceedsNestingDepth(text string, maxDepth int) bool {
	depth := 0
	inString, escaped := false, false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if inString {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '[', '{':
			depth++
			if depth > maxDepth {
				return true
			}
		case ']', '}':
			if depth > 0 {
				depth--
			}
		}
	}
	return false
}

// normalizeJSON converts json.Number values into Int (when integral) or Float
// so the interpreter and the native backend agree on JSON number semantics.
func normalizeJSON(v any) any {
	switch t := v.(type) {
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
		// Preserve integral values outside Int64 exactly. JSON accessors such
		// as json_uint can then decode the original UInt64 instead of seeing a
		// rounded float64.
		if !strings.ContainsAny(t.String(), ".eE") {
			return t
		}
		if f, err := t.Float64(); err == nil {
			return f
		}
		// Keep out-of-range decimal and exponent forms as JSON numbers. The
		// accessors can then report their own finite-Float/range errors instead
		// of changing the node into a JSON string.
		return t
	case []any:
		for i := range t {
			t[i] = normalizeJSON(t[i])
		}
		return t
	case map[string]any:
		for k := range t {
			t[k] = normalizeJSON(t[k])
		}
		return t
	default:
		return v
	}
}

func decodeJSONNode(text string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("trailing JSON")
		}
		return nil, err
	}
	return raw, nil
}

func jsonValue(text string, raw any) Value {
	return Value{Kind: VJSON, S: text, JSON: raw, JSONReady: true}
}

func jsonValueRaw(raw any) Value {
	return Value{Kind: VJSON, JSON: raw, JSONReady: true}
}

func jsonText(value Value) string {
	if value.S != "" || !value.JSONReady {
		return value.S
	}
	data, err := json.Marshal(value.JSON)
	if err != nil {
		return "null"
	}
	return string(data)
}

func jsonRawValue(v Value) (any, error) {
	if v.JSONReady {
		return v.JSON, nil
	}
	return decodeJSONNode(v.S)
}

func jsonNumberNode(text string) (json.Number, error) {
	raw, err := decodeJSONNode(text)
	if err != nil {
		return "", err
	}
	n, ok := raw.(json.Number)
	if !ok {
		return "", fmt.Errorf("JSON value is not a number")
	}
	return n, nil
}

func jsonNodeKind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case int64, float64, json.Number:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	default:
		return "unknown"
	}
}

// jsonObjectFieldsEmptyExcept accepts field sets encoded as pipe-delimited
// names (for example, "|kind|source|"). Fields outside allowedFields must be
// null, except names in emptyArrayFields may also hold an empty JSON array.
func jsonObjectFieldsEmptyExcept(raw any, candidateFields, allowedFields, emptyArrayFields string) bool {
	object, ok := raw.(map[string]any)
	if !ok || !validJSONFieldSet(candidateFields) || !validJSONFieldSet(allowedFields) || !validJSONFieldSet(emptyArrayFields) {
		return false
	}
	for _, key := range strings.Split(candidateFields, "|") {
		if key == "" {
			continue
		}
		value, exists := object[key]
		if !exists || jsonFieldSetContains(allowedFields, key) || value == nil {
			continue
		}
		if jsonFieldSetContains(emptyArrayFields, key) {
			if items, ok := value.([]any); ok && len(items) == 0 {
				continue
			}
		}
		return false
	}
	return true
}

// jsonObjectKeysAllowed checks a JSON object's keys without allocating,
// sorting, or materializing an Array[String]. This is the strict validator's
// fast path; callers can enumerate keys separately only when they need to
// report the first unknown field.
func jsonObjectKeysAllowed(raw any, allowedFields string) bool {
	object, ok := raw.(map[string]any)
	if !ok || !validJSONFieldSet(allowedFields) {
		return false
	}
	for key := range object {
		if !jsonFieldSetContains(allowedFields, key) {
			return false
		}
	}
	return true
}

func validJSONFieldSet(fields string) bool {
	if fields == "" {
		return true
	}
	if len(fields) < 3 || fields[0] != '|' || fields[len(fields)-1] != '|' {
		return false
	}
	for index := 1; index < len(fields); index++ {
		if fields[index] == '|' && fields[index-1] == '|' {
			return false
		}
	}
	return true
}

func jsonFieldSetContains(fields, key string) bool {
	if key == "" || strings.Contains(key, "|") || fields == "" {
		return false
	}
	return strings.Contains(fields, "|"+key+"|")
}

func (r *Runtime) httpRequestAuth(e *Expr, method, rawURL, body, token string) (Value, *Diagnostic) {
	if token == "" {
		return resVal(false, stringVal("empty authentication token")), nil
	}
	return r.doHTTP(method, rawURL, body, token)
}

func (r *Runtime) doHTTP(method, rawURL, body, token string) (Value, *Diagnostic) {
	if strings.IndexByte(rawURL, 0) >= 0 {
		return resVal(false, stringVal("URL contains NUL")), nil
	}
	req, err := http.NewRequestWithContext(r.Ctx.Ctx, method, rawURL, bytes.NewBufferString(body))
	if err != nil {
		return resVal(false, stringVal(err.Error())), nil
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := (&http.Client{Timeout: networkTimeout(r.Lim.MaxWallTimeMS)}).Do(req)
	if err != nil {
		return resVal(false, stringVal(err.Error())), nil
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(r.Lim.MaxSourceBytes)+1))
	if err != nil {
		return resVal(false, stringVal(err.Error())), nil
	}
	if len(data) > r.Lim.MaxSourceBytes {
		return resVal(false, stringVal("response exceeds configured input limit")), nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resVal(false, stringVal(fmt.Sprintf("HTTP status %d", resp.StatusCode))), nil
	}
	if !validUTF8(data) {
		return resVal(false, stringVal("response is not valid UTF-8")), nil
	}
	return resVal(true, stringVal(string(data))), nil
}

func (r *Runtime) httpRequest(e *Expr, method, rawURL, body string) (Value, *Diagnostic) {
	return r.doHTTP(method, rawURL, body, "")
}

func badDiag(e *Expr, msg string) *Diagnostic {
	return Diag(CatRuntime, e.Tok.Source, e.Tok.Line, e.Tok.Column, "%s", msg)
}
func numericFloat(v Value) float64 {
	if v.Kind == VInt {
		return float64(v.I)
	}
	if v.Kind == VUInt {
		return float64(v.U)
	}
	return v.F
}
func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func toBool(v Value) bool {
	switch v.Kind {
	case VNil:
		return false
	case VBool:
		return v.Bool
	case VInt:
		return v.I != 0
	case VUInt:
		return v.U != 0
	case VFloat:
		return v.F != 0 && !math.IsNaN(v.F)
	case VString:
		return v.S != ""
	case VBytes:
		return len(v.Bytes) > 0
	case VArray:
		return arrayLength(v) > 0
	case VOption:
		return v.Present
	case VResult:
		return v.OK
	}
	return true
}
func (r *Runtime) toInt(e *Expr, v Value) (Value, *Diagnostic) {
	switch v.Kind {
	case VInt:
		return v, nil
	case VUInt:
		if v.U > math.MaxInt64 {
			return nilVal(), r.fail(e, "UInt is outside Int range")
		}
		return intVal(int64(v.U)), nil
	case VBool:
		if v.Bool {
			return intVal(1), nil
		}
		return intVal(0), nil
	case VFloat:
		// float64(math.MaxInt64) rounds up to exactly 2^63. Use an
		// exclusive upper bound so that value cannot pass range validation
		// and wrap to MinInt64 during the conversion below.
		const int64Boundary = 9223372036854775808.0
		if !isFinite(v.F) || v.F < -int64Boundary || v.F >= int64Boundary {
			return nilVal(), r.fail(e, "float is outside Int range")
		}
		return intVal(int64(v.F)), nil
	case VString:
		n, err := strconv.ParseInt(v.S, 10, 64)
		if err != nil {
			return nilVal(), r.fail(e, "String must be a complete decimal String")
		}
		return intVal(n), nil
	}
	return nilVal(), r.fail(e, "int conversion is unsupported")
}

func (r *Runtime) toUInt(e *Expr, v Value, bits uint8) (Value, *Diagnostic) {
	var n uint64
	switch v.Kind {
	case VUInt:
		n = v.U
	case VInt:
		if v.I < 0 {
			return nilVal(), r.fail(e, "Int is outside unsigned range")
		}
		n = uint64(v.I)
	default:
		return nilVal(), r.fail(e, "unsigned conversion is unsupported")
	}
	if bits < 64 && n >= uint64(1)<<bits {
		return nilVal(), r.fail(e, "value is outside unsigned range")
	}
	return uintVal(bits, n), nil
}

func (r *Runtime) toFloat(e *Expr, v Value) (Value, *Diagnostic) {
	switch v.Kind {
	case VInt:
		z := float64(v.I)
		if !isFinite(z) {
			return nilVal(), r.fail(e, "conversion produced non-finite Float")
		}
		return floatVal(z), nil
	case VUInt:
		z := float64(v.U)
		if !isFinite(z) {
			return nilVal(), r.fail(e, "conversion produced non-finite Float")
		}
		return floatVal(z), nil
	case VFloat:
		if !isFinite(v.F) {
			return nilVal(), r.fail(e, "Float must be finite")
		}
		return v, nil
	case VString:
		z, err := strconv.ParseFloat(v.S, 64)
		if err != nil || !isFinite(z) {
			return nilVal(), r.fail(e, "invalid complete Float string")
		}
		return floatVal(z), nil
	}
	return nilVal(), r.fail(e, "float conversion is unsupported")
}

// normalizeSliceIndex maps a Python-style index (which may be negative) onto
// the range [0, length]. Indices outside the range are clamped, matching the
// forgiving behaviour Python programmers expect from slicing.
func normalizeSliceIndex(i, length int64) int64 {
	if i < 0 {
		i += length
	}
	if i < 0 {
		return 0
	}
	if i > length {
		return length
	}
	return i
}

// stringSlice implements string_slice with Python semantics: negative indices
// count from the end and out-of-range bounds are clamped rather than failing.
func (r *Runtime) stringSlice(a []Value) Value {
	rs := []rune(a[0].S)
	n := int64(len(rs))
	start := normalizeSliceIndex(a[1].I, n)
	end := normalizeSliceIndex(a[2].I, n)
	if end < start {
		end = start
	}
	return resVal(true, stringVal(string(rs[start:end])))
}

// arraySliceRange implements array_slice_range with the same Python semantics.
func (r *Runtime) arraySliceRange(a []Value) Value {
	items := arrayValues(a[0])
	n := int64(len(items))
	start := normalizeSliceIndex(a[1].I, n)
	end := normalizeSliceIndex(a[2].I, n)
	if end < start {
		end = start
	}
	out := make([]Value, end-start)
	copy(out, items[start:end])
	return arrVal(out)
}

// formatTemplate substitutes {} placeholders in order. {{ and }} are literal
// braces, and a missing argument leaves the placeholder untouched so mistakes
// are visible rather than silently dropped.
func formatTemplate(tmpl string, args []Value) string {
	var b strings.Builder
	next := 0
	for i := 0; i < len(tmpl); i++ {
		c := tmpl[i]
		if c == '{' {
			if i+1 < len(tmpl) && tmpl[i+1] == '{' {
				b.WriteByte('{')
				i++
				continue
			}
			if i+1 < len(tmpl) && tmpl[i+1] == '}' {
				if next < len(args) {
					b.WriteString(display(args[next]))
					next++
				} else {
					b.WriteString("{}")
				}
				i++
				continue
			}
		}
		if c == '}' && i+1 < len(tmpl) && tmpl[i+1] == '}' {
			b.WriteByte('}')
			i++
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func (r *Runtime) substring(e *Expr, a []Value) (Value, *Diagnostic) {
	rs := []rune(a[0].S)
	start, n := a[1].I, a[2].I
	if start < 0 || n < 0 || start > int64(len(rs)) || n > int64(len(rs))-start {
		return resVal(false, stringVal("substring range is out of bounds")), nil
	}
	return resVal(true, stringVal(string(rs[start:start+n]))), nil
}
func (r *Runtime) readFileLimited(path string) ([]byte, error) {
	limit := min(r.Lim.MaxSourceBytes, r.Lim.MaxStringBytes)
	used := r.Ctx.Memory
	if r.Ctx.shared != nil {
		used = r.Ctx.shared.memory.Load()
	}
	remaining := r.Lim.MaxMemoryBytes - used
	if remaining < int64(limit) {
		limit = int(max(remaining, 0))
	}
	data, err := r.Sandbox.ReadLimited(path, limit)
	if err != nil {
		return nil, err
	}
	if diagnostic := r.Ctx.account(int64(len(data)), nil, 1, 1); diagnostic != nil {
		return nil, errors.New(diagnostic.Message)
	}
	return data, nil
}

func (r *Runtime) readText(path string) (Value, *Diagnostic) {
	data, err := r.readFileLimited(path)
	if err != nil {
		return resVal(false, stringVal(err.Error())), nil
	}
	if !validUTF8(data) {
		return resVal(false, stringVal("file is not valid UTF-8")), nil
	}
	return resVal(true, stringVal(string(data))), nil
}
func (r *Runtime) spawn(e *Expr, name string) (Value, *Diagnostic) {
	f := r.Funcs[name]
	if f == nil || len(f.Params) != 0 {
		return nilVal(), r.fail(e, "thread worker '%s' must take no arguments", name)
	}
	if len(r.Threads) >= r.Lim.MaxWorkers {
		return nilVal(), r.fail(e, "worker limit exceeded")
	}
	ctx, cancel := context.WithCancel(r.Ctx.Ctx)
	t := &Thread{Done: make(chan struct{}), Cancel: cancel}
	r.Threads = append(r.Threads, t)
	threadsSnapshot := append([]*Thread(nil), r.Threads...)
	channelsSnapshot := append([]*Channel(nil), r.Channels...)
	budget := r.Ctx.shareBudget()
	channelSnapshot := make(map[string]Value)
	for n, b := range r.Global.Values {
		if b.Value.Kind == VChannel || b.Value.Kind == VShared {
			channelSnapshot[n] = b.Value
		}
	}
	go func() {
		defer close(t.Done)
		dispatchMu, dispatch := r.dispatchStateForWorker()
		wr := &Runtime{Prog: r.Prog, Checker: r.Checker, Funcs: r.Funcs, Global: newRunScope(nil), Lim: r.Lim, Sandbox: r.Sandbox, Ctx: &ExecContext{Ctx: ctx, Cancel: cancel, Lim: r.Lim, shared: budget}, Channels: channelsSnapshot, Threads: threadsSnapshot, Dispatch: dispatch, sharedDispatchMu: dispatchMu, Worker: true, discordRates: r.discordRates, discordCache: r.discordCache, discordAPIBaseURL: r.discordAPIBaseURL, discordGateway: r.discordGateway}
		wr.Worker = true
		for n, v := range channelSnapshot {
			_ = wr.Global.define(n, v, false)
		}
		child := newRunScope(wr.Global)
		child.ReturnType = mustResolve(wr.Checker.Env, f.Return)
		wr.Ctx.Calls = 1
		x := wr.execBlock(child, f.Body)
		if resourceDiag := wr.closeResources(nil); resourceDiag != nil {
			x.Diag = resourceDiag
		}
		if x.Diag != nil {
			frame := StackFrame{Function: name, Source: "<input>", Line: 1, Column: 1}
			if e != nil {
				frame.Line, frame.Column = e.Tok.Line, e.Tok.Column
				if e.Tok.Source != nil {
					frame.Source = e.Tok.Source.Name
				}
			}
			x.Diag.Stack = append(x.Diag.Stack, frame)
		}
		t.mu.Lock()
		if x.Diag != nil {
			t.Diag = x.Diag
			t.Result = nilVal()
		} else if x.Code == evalReturn {
			t.Result = x.Value
		} else {
			t.Result = nilVal()
		}
		t.mu.Unlock()
	}()
	return Value{Kind: VThread, Th: t}, nil
}
func (r *Runtime) join(e *Expr, t *Thread) (Value, *Diagnostic) {
	if t == nil {
		return nilVal(), r.fail(e, "invalid thread")
	}
	<-t.Done
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Joined = true
	if t.Diag != nil {
		return nilVal(), t.Diag
	}
	return cloneValue(t.Result), nil
}
func (r *Runtime) joinTimeout(e *Expr, t *Thread, ms int64) (Value, *Diagnostic) {
	if t == nil {
		return nilVal(), r.fail(e, "invalid thread")
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-t.Done:
		t.mu.Lock()
		defer t.mu.Unlock()
		t.Joined = true
		if t.Diag != nil {
			return resVal(false, stringVal(t.Diag.Message)), nil
		}
		return resVal(true, cloneValue(t.Result)), nil
	case <-timer.C:
		return resVal(false, stringVal("timeout")), nil
	}
}

// RunForREPL executes a checked snippet without discarding the session's observable output.
// The CLI rebuilds the checked declaration prefix for each snippet, so failed snippets
// never mutate the persistent definition set.
func (r *Runtime) RunForREPL() *Diagnostic {
	if r == nil || r.mir == nil {
		return Diag(CatArtifact, nil, 0, 0, "REPL execution requires validated MIR")
	}
	return r.runValidatedMIR(true)
}
