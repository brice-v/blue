package ml

import (
	"fmt"
	"strconv"
	"sync"

	"blue/borncgo/tensor"
)

// This file holds the plan cache behind ml.compile: a cache of optimised graphs
// keyed on the input's device/dtype/shape, so a model can be called with many
// shapes and recompiles on a guard miss. torch.compile behaves this way: a
// graph is specialised for the shapes it was traced with, and a shape change
// triggers a new capture instead of an error.

const maxCompiledPlans = 16

// Compiled is the plan cache behind ml.compile. Blue drives capture (it owns
// the model closure) and installs the optimised graph here.
type Compiled struct {
	mu    sync.Mutex
	plans map[string]*Graph
	// backwards holds the differentiated form of each plan, built lazily the
	// first time a compiled backward runs for that signature.
	backwards map[string]*backwardPlan
	order     [maxCompiledPlans]string
	orderHead int
	orderLen  int

	compiles       int
	backwardsBuilt int

	lastFwd *forwardCache
}

// forwardCache holds the activation slots of the most recent forward replay so
// a following backward can reuse them instead of replaying the forward graph
// again. It is only valid for the same input raw, graph plan, and parameter
// bindings.
type forwardCache struct {
	sig    string
	graph  *Graph
	input  *tensor.RawTensor
	params []paramRaw
	slots  []*tensor.RawTensor
}

type paramRaw struct {
	id  int
	raw *tensor.RawTensor
}

// NewCompiled builds an empty compiled-plan cache.
func NewCompiled() *Compiled {
	return &Compiled{plans: map[string]*Graph{}, backwards: map[string]*backwardPlan{}}
}

// BackwardPlan returns the differentiated form of the plan for x, building it
// on first use. It returns nil when x has no plan or the forward graph contains
// an op with no backward rule.
func (c *Compiled) BackwardPlan(x *Tensor) *backwardPlan {
	sig := signature(x)
	c.mu.Lock()
	g := c.plans[sig]
	bp := c.backwards[sig]
	c.mu.Unlock()
	return c.backwardPlanFor(sig, g, bp)
}

func (c *Compiled) backwardPlanFor(sig string, g *Graph, bp *backwardPlan) *backwardPlan {
	if bp != nil {
		return bp
	}
	if g == nil {
		return nil
	}
	built, err := BuildBackward(g)
	if err != nil {
		return nil
	}
	// BuildBackward already roots every parameter and raw-leaf gradient, so
	// the dead-code pass keeps exactly those outputs.
	built.graph.Optimize()

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.plans[sig] != g {
		return nil
	}
	if existing, ok := c.backwards[sig]; ok {
		return existing
	}
	c.backwards[sig] = built
	c.backwardsBuilt++
	return built
}

// signature is the guard key: device, dtype and shape of the input. The result
// is cached on the tensor because shapes are immutable and compiled loops call
// this on every replay.
func signature(t *Tensor) string {
	t.sigOnce.Do(func() {
		t.sig = computeSignature(t)
	})
	return t.sig
}

func computeSignature(t *Tensor) string {
	shape := t.Shape()
	buf := make([]byte, 0, 32+len(shape)*4)
	buf = append(buf, t.Device().String()...)
	buf = append(buf, '/')
	buf = append(buf, t.DType().String()...)
	buf = append(buf, '/')
	for i, s := range shape {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = strconv.AppendInt(buf, int64(s), 10)
	}
	return string(buf)
}

// Plan returns the graph for x's signature, or nil on a guard miss.
func (c *Compiled) Plan(x *Tensor) *Graph {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.plans[signature(x)]
}

// Install records a newly captured graph for the input that produced it. A
// bounded number of plans is kept, so a model called with many distinct shapes
// evicts the oldest plan rather than growing without limit.
func (c *Compiled) Install(x *Tensor, g *Graph) {
	c.mu.Lock()
	defer c.mu.Unlock()
	sig := signature(x)
	if _, ok := c.plans[sig]; ok {
		return
	}
	c.compiles++
	if c.orderLen == maxCompiledPlans {
		old := c.order[c.orderHead]
		c.order[c.orderHead] = ""
		c.orderHead = (c.orderHead + 1) % maxCompiledPlans
		c.orderLen--
		delete(c.plans, old)
		delete(c.backwards, old)
	}
	c.plans[sig] = g
	c.order[(c.orderHead+c.orderLen)%maxCompiledPlans] = sig
	c.orderLen++
}

// Run executes the plan for x, erroring on a guard miss (the caller should
// capture and Install first).
func (c *Compiled) Run(x *Tensor) (*Tensor, error) {
	sig := signature(x)
	c.mu.Lock()
	g := c.plans[sig]
	c.mu.Unlock()
	if g == nil {
		return nil, fmt.Errorf("compile: no plan for input %s", sig)
	}
	if g.input < 0 || g.input >= len(g.values) {
		return nil, fmt.Errorf("compile: graph has no valid input value")
	}
	in := g.values[g.input]
	if !x.Raw().Shape().Equal(in.shape) {
		return nil, fmt.Errorf("compile: graph captured for input shape %v, got %v", in.shape, x.Raw().Shape())
	}
	slots, err := g.replayInputSlots(x.Backend(), x.Raw())
	if err != nil {
		return nil, err
	}
	raw := slots[g.output]
	if raw == nil {
		return nil, fmt.Errorf("compile: graph value %d was not produced", g.output)
	}
	c.storeForwardCache(sig, g, x.Raw(), slots)
	return wrapRaw(x.Backend(), raw), nil
}

func (c *Compiled) storeForwardCache(sig string, g *Graph, input *tensor.RawTensor, slots []*tensor.RawTensor) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.backwards[sig] == nil {
		c.lastFwd = nil
		return
	}
	var params []paramRaw
	for id := range g.values {
		if p := g.values[id].param; p != nil {
			params = append(params, paramRaw{id: id, raw: p.Tensor().Raw()})
		}
	}
	c.lastFwd = &forwardCache{sig: sig, graph: g, input: input, params: params, slots: slots}
}

// takeForwardCache returns the cached forward slots when they still match the
// input, plan and current parameter bindings, clearing the cache either way.
func (c *Compiled) takeForwardCache(sig string, g *Graph, x *Tensor) ([]*tensor.RawTensor, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fc := c.lastFwd
	c.lastFwd = nil
	if fc == nil || fc.sig != sig || fc.graph != g || fc.input != x.Raw() {
		return nil, false
	}
	for _, p := range fc.params {
		if p.id < 0 || p.id >= len(g.values) {
			return nil, false
		}
		param := g.values[p.id].param
		if param == nil || param.Tensor().Raw() != p.raw {
			return nil, false
		}
	}
	return fc.slots, true
}

// Stats reports plan count and number of compilations.
func (c *Compiled) Stats() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return fmt.Sprintf("plans=%d compiles=%d backwards=%d", len(c.plans), c.compiles, c.backwardsBuilt)
}

// Backward runs the compiled backward for x, storing the resulting parameter
// gradients where borncgo's optimizer expects them (lastGrads) and on each
// tracked tensor's .grad.
//
// The seed is the gradient of the loss with respect to the forward output. A
// nil seed means "gradient of the sum of the output", matching a scalar loss
// over the output. Callers with a real loss (cross-entropy, MSE) pass its
// gradient so the compiled backward matches the training objective.
func (c *Compiled) Backward(x *Tensor) error {
	return c.BackwardWithSeed(x, nil)
}

// BackwardWithSeed is Backward with an explicit output-gradient seed.
func (c *Compiled) BackwardWithSeed(x *Tensor, seed *Tensor) error {
	sig := signature(x)
	c.mu.Lock()
	fg := c.plans[sig]
	bp := c.backwards[sig]
	c.mu.Unlock()
	if fg == nil {
		return fmt.Errorf("compile: no plan for input %s", sig)
	}
	bp = c.backwardPlanFor(sig, fg, bp)
	if bp == nil {
		return fmt.Errorf("compile: no backward plan for input %s", sig)
	}
	be := x.Backend()

	// Reuse the activations from the preceding forward replay when they still
	// match; otherwise replay the forward once to materialise them.
	slots, ok := c.takeForwardCache(sig, fg, x)
	if !ok {
		var err error
		slots, err = fg.replayInputSlots(be, x.Raw())
		if err != nil {
			return err
		}
	}
	leaves := make(map[int]*tensor.RawTensor, len(bp.leaves)+1)
	for fwdID, slot := range bp.leaves {
		leaves[slot] = slots[fwdID]
	}
	if seed != nil {
		if !tensor.Shape(seed.Shape()).Equal(fg.values[fg.output].shape) {
			return fmt.Errorf("compile: seed shape %v does not match output shape %v", seed.Shape(), fg.values[fg.output].shape)
		}
		leaves[bp.seed] = seed.Raw()
	} else {
		leaves[bp.seed] = onesShapeRaw(fg.values[fg.output].shape, be)
	}

	gradSlots, err := bp.graph.replaySlots(be, leaves)
	if err != nil {
		return err
	}
	grads := make(map[*tensor.RawTensor]*tensor.RawTensor, len(bp.paramGrads))
	for fwdID, slot := range bp.paramGrads {
		if slot < 0 || slot >= len(gradSlots) || gradSlots[slot] == nil {
			return fmt.Errorf("compile: gradient value %d was not produced", slot)
		}
		g := gradSlots[slot]
		// Key by the tensor the optimizer knows: a parameter's raw, or a raw
		// leaf's own value.
		v := &fg.values[fwdID]
		switch {
		case v.param != nil:
			grads[v.param.Tensor().Raw()] = g
		case v.raw != nil:
			grads[v.raw] = g
		}
	}

	// Store the gradients where the optimizer reads them, then hand each
	// tracked tensor its .grad, matching Tensor.Backward.
	setLastGrads(be, grads)
	for _, tt := range liveLeavesFor(registryFor(be)) {
		if !tt.requiresGrad.Load() {
			continue
		}
		if g, ok := grads[tt.t.Raw()]; ok && g != nil {
			tt.grad = wrapRaw(be, g)
		}
	}
	return nil
}

// onesShapeRaw returns a ones tensor of the given shape and device, used as the
// backward seed. The shape must be preserved: a flattened seed would make the
// first matmul see a 1D operand.
func onesShapeRaw(shape tensor.Shape, be tensor.Backend) *tensor.RawTensor {
	s := shape
	if s.NumElements() == 0 {
		s = tensor.Shape{1}
	}
	raw, err := tensor.NewRaw(s, tensor.Float32, be.Device())
	if err != nil {
		panic(err)
	}
	for i := range raw.AsFloat32() {
		raw.AsFloat32()[i] = 1
	}
	return raw
}
