package ml

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"weak"

	"blue/borncgo/autodiff"
	"blue/borncgo/backend/cpu"
	"blue/borncgo/tensor"
)

// DType and Device are borncgo's runtime type/device tags, re-exported so the
// rest of blue does not import borncgo directly.
type DType = tensor.DataType

const (
	Float32 = tensor.Float32
	Float64 = tensor.Float64
	Int32   = tensor.Int32
	Int64   = tensor.Int64
	Uint8   = tensor.Uint8
	Bool    = tensor.Bool
	Invalid = tensor.DataType(-1)
)

func ParseDType(s string) (DType, error) {
	switch strings.ToLower(s) {
	case "float32":
		return Float32, nil
	case "float64":
		return Float64, nil
	case "int32":
		return Int32, nil
	case "int64":
		return Int64, nil
	case "uint8":
		return Uint8, nil
	case "bool":
		return Bool, nil
	default:
		return Invalid, fmt.Errorf("invalid DType: %s", s)
	}
}

// Device is blue's own device tag (lowercase names, matching blue) mapped onto
// borncgo's device enum at the boundary.
type Device int

const (
	CPU Device = iota
	GPU
	INVALID
)

func (d Device) String() string {
	switch d {
	case CPU:
		return "cpu"
	case GPU:
		return "gpu"
	default:
		return "unknown"
	}
}

func ParseDevice(s string) (Device, error) {
	switch strings.ToLower(s) {
	case "cpu":
		return CPU, nil
	case "gpu":
		return GPU, nil
	default:
		return INVALID, fmt.Errorf("invalid Device: %s", s)
	}
}

// backends hold one borncgo autodiff backend per device. Tensors remember the
// backend they were created on, so ops run on the right device and each device
// keeps its own tape. Delegating autograd to borncgo is the whole point: blue
// only shapes the PyTorch-facing surface.
type bornTensor = tensor.Tensor[float32, tensor.Backend]

// RawTensor is the engine's low-level tensor exposed to the object layer.
type RawTensor = tensor.RawTensor

func validDType(dt DType) bool {
	switch dt {
	case Float32, Float64, Int32, Int64, Uint8, Bool:
		return true
	default:
		return false
	}
}

var (
	cpuEngine tensor.Backend
	gpuEngine tensor.Backend
	gpuErr    error
	recording = true
)

func init() {
	cpuEngine = autodiff.New(cpu.New())
	setRecording(cpuEngine, true)
}

// tapeOf returns the gradient tape of a backend that supports backprop.
func tapeOf(be tensor.Backend) *autodiff.GradientTape {
	if bc, ok := be.(autodiff.BackwardCapable); ok {
		return bc.GetTape()
	}
	return nil
}

func setRecording(be tensor.Backend, on bool) {
	if tp := tapeOf(be); tp != nil {
		if on {
			tp.StartRecording()
		} else {
			tp.StopRecording()
		}
	}
}

// ensureGPU lazily creates the WebGPU autodiff backend. The implementation is
// compiled in only for cgo builds (see gpu_cgo.go / gpu_stub.go).
func ensureGPU() tensor.Backend {
	if gpuEngine != nil || gpuErr != nil {
		return gpuEngine
	}
	be, err := newGPUEngine()
	if be == nil {
		setGPUError(err)
		return nil
	}
	gpuEngine = be
	setRecording(gpuEngine, recording)
	return gpuEngine
}

func setGPUError(err error) {
	if err == nil {
		err = fmt.Errorf("gpu backend unavailable")
	}
	gpuErr = err
}

// backendFor returns the backend for a blue device, erroring when the device is
// unavailable (for example gpu without a working WebGPU adapter).
func backendFor(d Device) (tensor.Backend, error) {
	switch d {
	case CPU:
		return cpuEngine, nil
	case GPU:
		if be := ensureGPU(); be != nil {
			return be, nil
		}
		return nil, fmt.Errorf("gpu device unavailable: %w", gpuErr)
	default:
		return nil, fmt.Errorf("unknown device %d", d)
	}
}

// backendForBorn maps a borncgo device back to the backend that owns it.
func backendForBorn(d tensor.Device) tensor.Backend {
	if d == tensor.CPU {
		return cpuEngine
	}
	if be := ensureGPU(); be != nil {
		return be
	}
	return cpuEngine
}

func mlDeviceOf(d tensor.Device) Device {
	if d == tensor.CPU {
		return CPU
	}
	return GPU
}

// Tensor is the blue-facing PyTorch-style tensor. It owns a borncgo tensor for
// storage and compute, and keeps the gradient bookkeeping PyTorch exposes
// (requires_grad and .grad).
type Tensor struct {
	t  *bornTensor
	be tensor.Backend

	requiresGrad atomic.Bool
	grad         *Tensor
	dtype        DType
	device       Device

	// retainGrad keeps a non-leaf tensor's gradient after Backward, matching
	// torch.Tensor.retain_grad. hooks run during Backward, matching
	// torch.Tensor.register_hook.
	retainGrad bool
	hooks      []func(*Tensor) *Tensor

	// viewStrides lets view ops (transpose/permute) report PyTorch-style strides
	// even though borncgo materializes the data behind them. nil means "use the
	// raw strides". See Strides and Offset for the materialization caveat.
	viewStrides []int

	sigOnce sync.Once
	sig     string
}

func wrap(t *bornTensor) *Tensor {
	// Keep the backend that actually produced the tensor rather than mapping the
	// device back to an engine. They agree for real backends, but a tracing
	// backend needs to stay attached so recorded ops keep flowing through it.
	d := t.Device()
	return &Tensor{t: t, be: t.Backend(), dtype: t.DType(), device: mlDeviceOf(d)}
}

func wrapRaw(be tensor.Backend, raw *tensor.RawTensor) *Tensor {
	return wrap(tensor.New[float32](raw, be))
}

func (t *Tensor) Shape() []int { return []int(t.t.Shape()) }

// Raw exposes the underlying borncgo raw tensor.
func (t *Tensor) Raw() *tensor.RawTensor { return t.t.Raw() }

// Backend exposes the backend a tensor was produced on, so the graph compiler
// can replay on the same engine.
func (t *Tensor) Backend() tensor.Backend { return t.be }

// WrapRaw wraps a raw tensor produced by a known backend.
func WrapRaw(be tensor.Backend, raw *tensor.RawTensor) *Tensor { return wrapRaw(be, raw) }

// Strides reports the tensor's strides. View ops (transpose/permute) record
// PyTorch-style strides in viewStrides, because borncgo materializes the data
// behind them; the reported layout matches what a PyTorch user expects even
// though the underlying buffer is contiguous.
func (t *Tensor) Strides() []int {
	if t.viewStrides != nil {
		return t.viewStrides
	}
	return t.t.Raw().Strides()
}

// Offset is always 0. borncgo materializes view ops, so every blue tensor owns
// a buffer whose first element is index 0. PyTorch reports a nonzero offset for
// some views; blue never creates those views.
func (t *Tensor) Offset() int    { return 0 }
func (t *Tensor) DType() DType   { return t.dtype }
func (t *Tensor) Device() Device { return t.device }
func (t *Tensor) Numel() int     { return t.t.NumElements() }

// Len returns the size of the first dimension
func (t *Tensor) Len() (int, error) {
	s := t.Shape()
	if len(s) == 0 {
		return 0, fmt.Errorf("len() of a 0-d tensor")
	}
	return s[0], nil
}

func (t *Tensor) IsContiguous() bool {
	s, st := t.Shape(), t.Strides()
	acc := 1
	for i, v := range slices.Backward(s) {
		if v != 1 && st[i] != acc {
			return false
		}
		acc *= v
	}
	return true
}

func (t *Tensor) String() string {
	return t.repr()
}

// ContiguousData returns the logical elements in row-major order as float32.
// Bool and int payloads (comparison and index results) are converted to
// 0/1/values so the object layer can read every dtype the same way.
func (t *Tensor) ContiguousData() []float32 {
	raw := t.t.Raw()
	if !t.isRawContiguous() {
		return t.stridedData()
	}
	switch raw.DType() {
	case tensor.Bool:
		b := raw.AsBool()
		out := make([]float32, len(b))
		for i, v := range b {
			if v {
				out[i] = 1
			}
		}
		return out
	case tensor.Int32:
		n := raw.AsInt32()
		out := make([]float32, len(n))
		for i, v := range n {
			out[i] = float32(v)
		}
		return out
	case tensor.Int64:
		n := raw.AsInt64()
		out := make([]float32, len(n))
		for i, v := range n {
			out[i] = float32(v)
		}
		return out
	case tensor.Uint8:
		n := raw.AsUint8()
		out := make([]float32, len(n))
		for i, v := range n {
			out[i] = float32(v)
		}
		return out
	case tensor.Float64:
		f := raw.AsFloat64()
		out := make([]float32, len(f))
		for i, v := range f {
			out[i] = float32(v)
		}
		return out
	default:
		return slices.Clone(raw.AsFloat32())
	}
}

func (t *Tensor) RawData() []float32 { return t.ContiguousData() }

func (t *Tensor) Item() (float32, error) {
	if t.Numel() != 1 {
		return float32(math.NaN()), fmt.Errorf("Item: tensor does not hold exactly 1 element")
	}
	return t.t.Data()[0], nil
}

func (t *Tensor) RequiresGrad() bool { return t.requiresGrad.Load() }

func (t *Tensor) SetRequiresGrad(on bool) {
	t.requiresGrad.Store(on)
	reg := registryFor(t.be)
	reg.mu.Lock()
	if on {
		reg.tracked[weak.Make(t)] = struct{}{}
		reg.hasTracked.Store(true)
	} else {
		delete(reg.tracked, weak.Make(t))
		if len(reg.tracked) == 0 {
			reg.hasTracked.Store(false)
		}
	}
	reg.mu.Unlock()
}

func (t *Tensor) Grad() *Tensor     { return t.grad }
func (t *Tensor) SetGrad(g *Tensor) { t.grad = g }
func (t *Tensor) ZeroGrad()         { t.grad = nil }

// Detach returns a copy that shares the value but is cut out of the graph, like
// torch.Tensor.detach.
func (t *Tensor) Detach() *Tensor { return wrap(t.t.Detach()) }

// Clone returns a deep copy that stays connected to the autograd graph, like
// torch.Tensor.clone: the copy records an identity op, so gradients flow back to
// the original. Use Detach for a copy cut out of the graph. Non-float tensors
// have nothing to differentiate, so they are deep copied without tracking.
func (t *Tensor) Clone() *Tensor {
	if t.dtype != Float32 && t.dtype != Float64 {
		return wrap(t.t.Detach())
	}
	out := wrapRaw(t.be, t.be.AddScalar(t.t.Raw(), float32(0)))
	out.requiresGrad.Store(t.requiresGrad.Load())
	return out
}

// tracked holds a weak reference to every leaf that requires grad, so Backward
// can attach its gradient to the blue tensor. Because the reference is weak,
// the set does not keep leaves alive and is bounded by live leaves rather than
// by every leaf ever created. liveLeaves prunes entries whose tensor has been
// collected. The mutex guards the map.
type leafRegistry struct {
	mu          sync.Mutex
	tracked     map[weak.Pointer[Tensor]]struct{}
	retained    map[weak.Pointer[Tensor]]struct{}
	hasTracked  atomic.Bool
	hasRetained atomic.Bool
}

var leafRegistries sync.Map

func registryFor(be tensor.Backend) *leafRegistry {
	if reg, ok := leafRegistries.Load(be); ok {
		return reg.(*leafRegistry)
	}
	reg := &leafRegistry{
		tracked:  map[weak.Pointer[Tensor]]struct{}{},
		retained: map[weak.Pointer[Tensor]]struct{}{},
	}
	actual, _ := leafRegistries.LoadOrStore(be, reg)
	return actual.(*leafRegistry)
}

// liveLeaves snapshots the tracked leaves, dropping the ones the garbage
// collector has reclaimed, so the graph walk does not hold the lock while it
// calls into the engine.
func liveLeavesFor(reg *leafRegistry) []*Tensor {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	out := make([]*Tensor, 0, len(reg.tracked))
	for wp := range reg.tracked {
		if t := wp.Value(); t != nil {
			out = append(out, t)
		} else {
			delete(reg.tracked, wp)
		}
	}
	if len(reg.tracked) == 0 {
		reg.hasTracked.Store(false)
	}
	return out
}

func liveLeaves() []*Tensor {
	out := make([]*Tensor, 0)
	leafRegistries.Range(func(_, value any) bool {
		out = append(out, liveLeavesFor(value.(*leafRegistry))...)
		return true
	})
	return out
}

func hasLiveTrackedLeaf(be tensor.Backend) bool {
	reg := registryFor(be)
	if !reg.hasTracked.Load() {
		return false
	}
	reg.mu.Lock()
	defer reg.mu.Unlock()
	for wp := range reg.tracked {
		if wp.Value() == nil {
			delete(reg.tracked, wp)
		} else {
			return true
		}
	}
	reg.hasTracked.Store(false)
	return false
}

func needsGradient(a *Tensor) bool {
	tp := tapeOf(a.be)
	if tp == nil || !tp.IsRecording() {
		return false
	}
	if a.requiresGrad.Load() {
		return true
	}
	reg := registryFor(a.be)
	if !reg.hasTracked.Load() {
		return false
	}
	reg.mu.Lock()
	leaves := make(map[*RawTensor]struct{}, len(reg.tracked))
	for wp := range reg.tracked {
		if t := wp.Value(); t != nil {
			leaves[t.t.Raw()] = struct{}{}
		} else {
			delete(reg.tracked, wp)
		}
	}
	reg.mu.Unlock()
	if len(leaves) == 0 {
		reg.hasTracked.Store(false)
		return false
	}
	root := a.t.Raw()
	if _, ok := leaves[root]; ok {
		return true
	}
	reachable := map[*RawTensor]struct{}{root: {}}
	ops := tp.Operations()
	for _, op := range slices.Backward(ops) {

		if _, ok := reachable[op.Output()]; !ok {
			continue
		}
		for _, in := range op.Inputs() {
			if _, ok := leaves[in]; ok {
				return true
			}
			reachable[in] = struct{}{}
		}
	}
	return false
}

// retained holds a weak reference to tensors that asked for a non-leaf gradient
// (RetainGrad) or registered a hook, so Backward can find them after the graph
// walk. Like tracked, it does not keep tensors alive.
func liveRetainedFor(reg *leafRegistry) []*Tensor {
	reg.mu.Lock()
	defer reg.mu.Unlock()
	out := make([]*Tensor, 0, len(reg.retained))
	for wp := range reg.retained {
		if t := wp.Value(); t != nil {
			out = append(out, t)
		} else {
			delete(reg.retained, wp)
		}
	}
	if len(reg.retained) == 0 {
		reg.hasRetained.Store(false)
	}
	return out
}

// RetainGrad keeps this tensor's gradient after Backward even though it is not a
// leaf, matching torch.Tensor.retain_grad.
func (t *Tensor) RetainGrad() {
	t.retainGrad = true
	reg := registryFor(t.be)
	reg.mu.Lock()
	reg.retained[weak.Make(t)] = struct{}{}
	reg.hasRetained.Store(true)
	reg.mu.Unlock()
}

// RegisterHook adds a function that Backward calls with this tensor's gradient.
// The value a hook returns replaces the gradient passed to the next hook,
// matching torch.Tensor.register_hook.
func (t *Tensor) RegisterHook(fn func(grad *Tensor) *Tensor) {
	t.hooks = append(t.hooks, fn)
	reg := registryFor(t.be)
	reg.mu.Lock()
	reg.retained[weak.Make(t)] = struct{}{}
	reg.hasRetained.Store(true)
	reg.mu.Unlock()
}

// Backward runs reverse-mode autodiff on borncgo's tape and stores the leaf
// gradients on the tensors.
//
// borncgo's tape seeds the *last recorded operation*, not the tensor passed in,
// so we append one connected op (loss + 0) to make the loss graph the walk root
// even when other operations ran after the loss was built.
// lastGradsByBackend holds the raw gradient map from the most recent Backward,
// keyed by the backend that produced it. borncgo's optimizers consume the map
// directly, so it is kept until the next Backward on that backend. Keying by
// backend keeps a CPU graph and a GPU graph from clobbering each other; two
// models on the same backend still share the most recent backward, which is the
// single-graph-at-a-time model blue documents.
type lastGradsEntry struct {
	grads map[*tensor.RawTensor]*tensor.RawTensor
}

var lastGradsByBackend sync.Map

func setLastGrads(be tensor.Backend, grads map[*tensor.RawTensor]*tensor.RawTensor) {
	lastGradsByBackend.Store(be, lastGradsEntry{grads: grads})
}

func lastGradsFor(be tensor.Backend) map[*tensor.RawTensor]*tensor.RawTensor {
	entry, ok := lastGradsByBackend.Load(be)
	if !ok {
		return nil
	}
	return entry.(lastGradsEntry).grads
}

func (t *Tensor) Backward() error {
	if t.Numel() != 1 {
		return fmt.Errorf("backward: expected a scalar loss, got shape %v", t.Shape())
	}
	be := t.be
	tp := tapeOf(be)
	if tp == nil {
		return fmt.Errorf("backward: no tape for device %s", t.Device())
	}
	if tp.NumOps() == 0 {
		return fmt.Errorf("backward: tensor is not part of a graph")
	}

	// Free the previous step's gradient buffers (held for the optimizer) before
	// computing new ones, so GPU grad memory does not accumulate across steps.
	if prev := lastGradsFor(be); prev != nil {
		autodiff.ReleaseGradients(prev)
		setLastGrads(be, nil)
	}

	one := tensor.Ones[float32](tensor.Shape(t.Shape()), be)

	var grads map[*tensor.RawTensor]*tensor.RawTensor
	err := func() (e error) {
		defer func() {
			if r := recover(); r != nil {
				e = fmt.Errorf("%v", r)
			}
		}()
		grads = tp.BackwardFrom(t.t.Raw(), one.Raw(), be)
		return nil
	}()
	if err != nil {
		return err
	}
	tp.Clear()
	setLastGrads(be, grads)

	// Accumulate outside the tape so gradient bookkeeping never becomes part of
	// the next graph.
	was := tp.IsRecording()
	tp.StopRecording()
	defer func() {
		if was {
			tp.StartRecording()
		}
	}()

	// Attach gradients to leaves and to retained non-leaves, and run hooks.
	processed := map[*Tensor]bool{}
	attach := func(tt *Tensor) {
		if processed[tt] {
			return
		}
		processed[tt] = true
		g, ok := grads[tt.t.Raw()]
		if !ok || g == nil {
			return
		}
		gt := wrapRaw(be, g)
		if tt.requiresGrad.Load() || tt.retainGrad {
			if tt.grad == nil {
				tt.grad = gt
			} else {
				tt.grad = wrapRaw(be, be.Add(tt.grad.t.Raw(), gt.t.Raw()))
			}
		}
		for _, h := range tt.hooks {
			gt = h(gt)
		}
	}
	reg := registryFor(be)
	for _, tt := range liveLeavesFor(reg) {
		attach(tt)
	}
	for _, tt := range liveRetainedFor(reg) {
		attach(tt)
	}
	return nil
}

// AutogradGrad computes the gradients of a scalar output with respect to the
// given inputs and returns them without storing anything on the inputs,
// matching torch.autograd.grad. The tape is left intact, so a later Backward
// still works. An input that is not part of the graph gets a nil entry.
func AutogradGrad(output *Tensor, inputs []*Tensor) ([]*Tensor, error) {
	if output.Numel() != 1 {
		return nil, fmt.Errorf("autograd_grad: output must be a scalar, got shape %v", output.Shape())
	}
	be := output.be
	tp := tapeOf(be)
	if tp == nil {
		return nil, fmt.Errorf("autograd_grad: no tape for device %s", output.Device())
	}
	if tp.NumOps() == 0 {
		return nil, fmt.Errorf("autograd_grad: output is not part of a graph")
	}
	one := tensor.Ones[float32](tensor.Shape(output.Shape()), be)
	var grads map[*tensor.RawTensor]*tensor.RawTensor
	err := func() (e error) {
		defer func() {
			if r := recover(); r != nil {
				e = fmt.Errorf("%v", r)
			}
		}()
		grads = tp.BackwardFrom(output.t.Raw(), one.Raw(), be)
		return nil
	}()
	if err != nil {
		return nil, err
	}
	out := make([]*Tensor, len(inputs))
	for i, in := range inputs {
		if g, ok := grads[in.t.Raw()]; ok && g != nil {
			out[i] = wrapRaw(be, g)
		}
	}
	return out, nil
}

// SetGradEnabled turns tape recording on or off and returns the previous value,
// so a no_grad wrapper can restore it. This is how no_grad is implemented now.
func SetGradEnabled(on bool) bool {
	prev := recording
	recording = on
	setRecording(cpuEngine, on)
	if gpuEngine != nil {
		setRecording(gpuEngine, on)
	}
	return prev
}

// NewTensor builds a tensor of the requested dtype from float32 data. The
// storage matches the dtype, so a float64 tensor holds a float64 buffer and an
// int32 tensor holds an int32 buffer; the dtype tag is not cosmetic. Float32
// (and the zero value Invalid) is the fast path.
func NewTensor(data []float32, shape []int, dtype DType, device Device) (out *Tensor, err error) {
	defer recoverAsError(&err)
	switch dtype {
	case Float32, Invalid:
		return newFloat32Tensor(data, shape, device)
	case Float64:
		d := make([]float64, len(data))
		for i, v := range data {
			d[i] = float64(v)
		}
		return NewFloat64Tensor(d, shape, device)
	case Int32:
		d := make([]int32, len(data))
		for i, v := range data {
			d[i] = int32(v)
		}
		return NewInt32Tensor(d, shape, device)
	case Int64:
		d := make([]int64, len(data))
		for i, v := range data {
			d[i] = int64(v)
		}
		return NewInt64Tensor(d, shape, device)
	case Uint8:
		d := make([]uint8, len(data))
		for i, v := range data {
			d[i] = uint8(v)
		}
		return NewUint8Tensor(d, shape, device)
	case Bool:
		d := make([]bool, len(data))
		for i, v := range data {
			d[i] = v != 0
		}
		return NewBoolTensor(d, shape, device)
	default:
		return nil, fmt.Errorf("NewTensor: unsupported dtype %s", dtype)
	}
}

// NewTensorWithFill allocates a raw tensor of shape and dtype on device and
// fills it in place, avoiding an intermediate typed slice and a second copy.
func NewTensorWithFill(shape []int, dtype DType, device Device, fill func(*RawTensor)) (out *Tensor, err error) {
	defer recoverAsError(&err)
	be, err := backendFor(device)
	if err != nil {
		return nil, err
	}
	dt := dtype
	if dt == Invalid {
		dt = Float32
	}
	if !validDType(dt) {
		return nil, fmt.Errorf("NewTensorWithFill: unsupported dtype %s", dtype)
	}
	out, err = buildRaw(shape, tensor.DataType(dt), be, fill)
	if err != nil {
		return nil, err
	}
	out.dtype = dt
	out.device = device
	return out, nil
}

func newFloat32Tensor(data []float32, shape []int, device Device) (*Tensor, error) {
	be, err := backendFor(device)
	if err != nil {
		return nil, err
	}
	bt, err := tensor.FromSlice[float32](data, tensor.Shape(shape), be)
	if err != nil {
		return nil, err
	}
	tt := wrap(bt)
	tt.dtype = Float32
	tt.device = device
	return tt, nil
}

// NewTensorOwned is retained for the object layer's decoder.
func NewTensorOwned(data []float32, shape []int, dtype DType, device Device) (*Tensor, error) {
	return NewTensor(data, shape, dtype, device)
}

// GPUAvailable reports whether a GPU backend can be created on this machine.
func GPUAvailable() bool {
	return gpuIsAvailable()
}

// To returns a copy of the tensor on the requested device. Like PyTorch's
// Tensor.to, this is a data transfer, not a graph operation. It preserves the
// dtype tag but the new storage is the given device's default (float32).
func (t *Tensor) To(device Device) (*Tensor, error) {
	if t.device == device {
		return t, nil
	}
	src := t.ContiguousRaw()
	var srcBytes []byte
	nbytes := t.Numel() * src.DType().Size()
	if nbytes > 0 {
		srcBytes = src.Data()[:nbytes]
	}
	out, err := NewTensorWithFill(t.Shape(), t.dtype, device, func(dst *RawTensor) {
		if nbytes > 0 {
			copy(dst.Data()[:nbytes], srcBytes)
		}
	})
	if err != nil {
		return nil, err
	}
	// A device move is a host copy, so the graph is not carried across devices
	// (the engine has no cross-device autodiff). The tracking flag is preserved
	// so the moved tensor can start a new graph.
	if t.requiresGrad.Load() {
		out.SetRequiresGrad(true)
	}
	return out, nil
}

// Cast returns a tensor with a different dtype on the same device, matching
// PyTorch's to(dtype).
func (t *Tensor) Cast(dtype DType) (*Tensor, error) {
	if t.dtype == dtype {
		return t, nil
	}
	return wrapRaw(t.be, t.be.Cast(t.t.Raw(), dtype)), nil
}

// helpers shared by the ops.

func normalizeDim(shape []int, dim int) (int, error) {
	if dim < 0 {
		dim += len(shape)
	}
	if dim < 0 || dim >= len(shape) {
		return 0, fmt.Errorf("dim %d out of range for shape %v", dim, shape)
	}
	return dim, nil
}

func normalizeDims(shape []int, dims []int) ([]int, error) {
	if dims == nil {
		all := make([]int, len(shape))
		for i := range shape {
			all[i] = i
		}
		return all, nil
	}
	out := make([]int, len(dims))
	for i, d := range dims {
		rd, err := normalizeDim(shape, d)
		if err != nil {
			return nil, err
		}
		out[i] = rd
	}
	return out, nil
}

// descendingDims sorts high to low so dropping an axis never shifts one still
// to be reduced.
func descendingDims(dims []int) []int {
	out := slices.Clone(dims)
	slices.Sort(out)
	slices.Reverse(out)
	return out
}

// asFloat casts a non-float tensor (bool masks, int indices) to float32 so it
// can take part in arithmetic and reductions.
func asFloat(a *Tensor) *Tensor {
	a = a.contig()
	if a.dtype == Float32 {
		return a
	}
	f := wrapRaw(a.be, a.be.Cast(a.t.Raw(), tensor.Float32))
	f.dtype = Float32
	return f
}

// The tensor repr mirrors PyTorch's (torch/_tensor_str.py): the same
// int_mode/sci_mode formatting, the same column padding, the same line wrapping
// at 80 columns, and the same summarization of tensors larger than 1000
// elements. The goal is that tensor([[...]]) looks the way a PyTorch user
// expects, including the trailing "." on integral floats. Booleans are the one
// exception: blue spells them "true"/"false".

const (
	printPrecision = 4
	printThreshold = 1000
	printEdgeItems = 3
	printLineWidth = 80
)

type printKind int

const (
	pkFloat printKind = iota
	pkInt
	pkBool
)

// pval is one printable element. Only the field matching kind is valid.
type pval struct {
	kind printKind
	f    float64
	i    int64
	b    bool
}

func (v pval) raw() string {
	switch v.kind {
	case pkBool:
		if v.b {
			return "true"
		}
		return "false"
	case pkInt:
		return strconv.FormatInt(v.i, 10)
	default:
		return strconv.FormatFloat(v.f, 'g', -1, 64)
	}
}

type printReader struct {
	shape      []int
	row        []int
	raw        *tensor.RawTensor
	dtype      tensor.DataType
	floating   bool
	contiguous bool
	baseOffset int
	strides    []int
	f32        []float32
	f64        []float64
	i32        []int32
	i64        []int64
	u8         []uint8
	bl         []bool
}

func (t *Tensor) printReader() *printReader {
	raw := t.t.Raw()
	dt := raw.DType()
	r := &printReader{shape: t.t.Shape(), raw: raw, dtype: dt, floating: dt == tensor.Float32 || dt == tensor.Float64}
	if !t.isRawContiguous() {
		r.baseOffset = raw.Offset() / dt.Size()
		r.strides = raw.Strides()
		r.row = rowMajorStrides(r.shape)
		return r
	}
	r.contiguous = true
	if t.Numel() == 0 {
		return r
	}
	switch dt {
	case tensor.Float64:
		r.f64 = raw.AsFloat64()
	case tensor.Int32:
		r.i32 = raw.AsInt32()
	case tensor.Int64:
		r.i64 = raw.AsInt64()
	case tensor.Uint8:
		r.u8 = raw.AsUint8()
	case tensor.Bool:
		r.bl = raw.AsBool()
	default:
		r.f32 = raw.AsFloat32()
	}
	return r
}

func (r *printReader) at(flat int) pval {
	if !r.contiguous {
		rem := flat
		src := 0
		for i := range r.shape {
			c := rem / r.row[i]
			rem %= r.row[i]
			src += c * r.strides[i]
		}
		return pval{kind: pkFloat, f: float64(r.raw.Float32At(r.baseOffset + src))}
	}
	switch r.dtype {
	case tensor.Float64:
		return pval{kind: pkFloat, f: r.f64[flat]}
	case tensor.Int32:
		return pval{kind: pkInt, i: int64(r.i32[flat])}
	case tensor.Int64:
		return pval{kind: pkInt, i: r.i64[flat]}
	case tensor.Uint8:
		return pval{kind: pkInt, i: int64(r.u8[flat])}
	case tensor.Bool:
		return pval{kind: pkBool, b: r.bl[flat]}
	default:
		return pval{kind: pkFloat, f: float64(r.f32[flat])}
	}
}

// tensorPrinter holds the computed column width and format mode for one tensor.
type tensorPrinter struct {
	floating  bool
	intMode   bool
	sciMode   bool
	maxWidth  int
	precision int
}

func newTensorPrinter(vals []pval, floating bool) *tensorPrinter {
	p := &tensorPrinter{
		floating:  floating,
		intMode:   true,
		maxWidth:  1,
		precision: printPrecision,
	}
	if !floating {
		for _, v := range vals {
			if s := v.raw(); len(s) > p.maxWidth {
				p.maxWidth = len(s)
			}
		}
		return p
	}

	nonzero := make([]float64, 0, len(vals))
	for _, v := range vals {
		if math.IsInf(v.f, 0) || math.IsNaN(v.f) || v.f == 0 {
			continue
		}
		nonzero = append(nonzero, v.f)
	}
	if len(nonzero) == 0 {
		return p
	}

	minAbs, maxAbs := math.Abs(nonzero[0]), math.Abs(nonzero[0])
	for _, f := range nonzero {
		if a := math.Abs(f); a < minAbs {
			minAbs = a
		} else if a > maxAbs {
			maxAbs = a
		}
	}
	for _, f := range nonzero {
		if f != math.Ceil(f) {
			p.intMode = false
			break
		}
	}
	p.sciMode = maxAbs/minAbs > 1000.0 || maxAbs > 1.0e8 || minAbs < 1.0e-4

	for _, f := range nonzero {
		var w int
		switch {
		case p.intMode && !p.sciMode:
			w = len(fmt.Sprintf("%.0f", f)) + 1 // room for the trailing "."
		case p.sciMode:
			w = len(fmt.Sprintf("%.*e", p.precision, f))
		default:
			w = len(fmt.Sprintf("%.*f", p.precision, f))
		}
		if w > p.maxWidth {
			p.maxWidth = w
		}
	}
	return p
}

func (p *tensorPrinter) format(v pval) string {
	var ret string
	if p.floating {
		switch {
		case p.sciMode:
			ret = fmt.Sprintf("%.*e", p.precision, v.f)
		case p.intMode:
			ret = fmt.Sprintf("%.0f", v.f)
			if !math.IsInf(v.f, 0) && !math.IsNaN(v.f) {
				ret += "."
			}
		default:
			ret = fmt.Sprintf("%.*f", p.precision, v.f)
		}
	} else {
		ret = v.raw()
	}
	if pad := p.maxWidth - len(ret); pad > 0 {
		return strings.Repeat(" ", pad) + ret
	}
	return ret
}

func (p *tensorPrinter) render(shape []int, r *printReader, offset, indent int, summarize bool) string {
	dim := len(shape)
	if dim == 0 {
		return p.format(r.at(offset))
	}
	if dim == 1 {
		return p.renderVector(r, offset, shape[0], indent, summarize)
	}

	rowSize := 1
	for _, s := range shape[1:] {
		rowSize *= s
	}
	sliceAt := func(i int) string {
		return p.render(shape[1:], r, offset+i*rowSize, indent+1, summarize)
	}
	var slices []string
	if n := shape[0]; summarize && n > 2*printEdgeItems {
		for i := range printEdgeItems {
			slices = append(slices, sliceAt(i))
		}
		slices = append(slices, "...")
		for i := n - printEdgeItems; i < n; i++ {
			slices = append(slices, sliceAt(i))
		}
	} else {
		for i := 0; i < shape[0]; i++ {
			slices = append(slices, sliceAt(i))
		}
	}
	sep := "," + strings.Repeat("\n", dim-1) + strings.Repeat(" ", indent+1)
	return "[" + strings.Join(slices, sep) + "]"
}

func (p *tensorPrinter) renderVector(r *printReader, offset, count, indent int, summarize bool) string {
	elementLength := p.maxWidth + 2
	elementsPerLine := max((printLineWidth-indent)/elementLength, 1)

	n := count
	var data []string
	switch {
	case summarize && printEdgeItems == 0:
		data = []string{"..."}
	case summarize && n > 2*printEdgeItems:
		for i := range printEdgeItems {
			data = append(data, p.format(r.at(offset+i)))
		}
		data = append(data, " ...")
		for i := n - printEdgeItems; i < n; i++ {
			data = append(data, p.format(r.at(offset+i)))
		}
	default:
		for i := range n {
			data = append(data, p.format(r.at(offset+i)))
		}
	}

	var lines []string
	for i := 0; i < len(data); i += elementsPerLine {
		end := min(i+elementsPerLine, len(data))
		lines = append(lines, strings.Join(data[i:end], ", "))
	}
	sep := "," + "\n" + strings.Repeat(" ", indent+1)
	return "[" + strings.Join(lines, sep) + "]"
}

// summarizeValues returns the elements PyTorch would keep for a summarized
// tensor: the first and last printEdgeItems along every dimension.
func summarizeValues(shape []int, r *printReader) []pval {
	var out []pval
	var walk func(dim, offset int)
	walk = func(dim, offset int) {
		if dim == len(shape) {
			out = append(out, r.at(offset))
			return
		}
		// Offset of the next element along dim in the row-major layout.
		step := 1
		for _, s := range shape[dim+1:] {
			step *= s
		}
		n := shape[dim]
		if n > 2*printEdgeItems {
			for i := range printEdgeItems {
				walk(dim+1, offset+i*step)
			}
			for i := n - printEdgeItems; i < n; i++ {
				walk(dim+1, offset+i*step)
			}
			return
		}
		for i := range n {
			walk(dim+1, offset+i*step)
		}
	}
	walk(0, 0)
	return out
}

// repr renders the tensor the way PyTorch's repr does.
func (t *Tensor) repr() string {
	shape := t.Shape()
	reader := t.printReader()
	numel := t.Numel()
	summarize := numel > printThreshold
	var shown []pval
	if summarize {
		shown = summarizeValues(shape, reader)
	} else {
		shown = make([]pval, numel)
		for i := range shown {
			shown[i] = reader.at(i)
		}
	}
	p := newTensorPrinter(shown, reader.floating)

	prefix := "tensor("
	var tensorStr string
	if numel == 0 {
		tensorStr = "[]"
	} else {
		tensorStr = p.render(shape, reader, 0, len(prefix), summarize)
	}

	var suffixes []string
	if t.device != CPU {
		suffixes = append(suffixes, "device='"+t.device.String()+"'")
	}
	if numel == 0 && len(shape) != 1 {
		suffixes = append(suffixes, "size="+shapeString(shape))
	}
	if !isDefaultDType(t.dtype) {
		suffixes = append(suffixes, "dtype="+t.dtype.String())
	}
	if t.requiresGrad.Load() {
		suffixes = append(suffixes, "requires_grad=True")
	}
	return addSuffixes(prefix+tensorStr, suffixes, len(prefix))
}

// isDefaultDType reports the dtypes PyTorch prints without an explicit suffix:
// float32 (blue's default), bool, and int64. Invalid is blue's zero value for
// float32.
func isDefaultDType(d DType) bool {
	return d == Float32 || d == Invalid || d == Int64 || d == Bool
}

func shapeString(shape []int) string {
	parts := make([]string, len(shape))
	for i, s := range shape {
		parts[i] = strconv.Itoa(s)
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

// addSuffixes appends ", suffix" clauses, wrapping to a new line when the line
// would exceed printLineWidth, then closes the repr with ")".
func addSuffixes(tensorStr string, suffixes []string, indent int) string {
	var b strings.Builder
	b.WriteString(tensorStr)
	lastLineLen := len(tensorStr) - strings.LastIndex(tensorStr, "\n") + 1
	for _, s := range suffixes {
		if lastLineLen+len(s)+2 > printLineWidth {
			b.WriteString(",\n" + strings.Repeat(" ", indent) + s)
			lastLineLen = indent + len(s)
		} else {
			b.WriteString(", " + s)
			lastLineLen += len(s) + 2
		}
	}
	b.WriteString(")")
	return b.String()
}
