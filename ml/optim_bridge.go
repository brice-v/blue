package ml

import (
	"fmt"
	"math"

	"blue/borncgo/nn"
	"blue/borncgo/optim"
	"blue/borncgo/tensor"
)

// OptimBinding pairs a borncgo parameter with the blue tensor it updates.
//
// Two cases exist:
//   - A raw blue tensor (a leaf the user owns). It is wrapped in a borncgo
//     parameter, and after Step the tensor's storage is rebound to the
//     parameter's new tensor, so every holder of the blue tensor sees the
//     update.
//   - A module-owned parameter. The module rebinds it, so Tensor is nil.
type OptimBinding struct {
	Param  *Param
	Tensor *Tensor
}

// BindTensor wraps a blue tensor so it can be optimized directly, without an
// nn module. This is what makes custom models trainable.
func BindTensor(name string, t *Tensor) OptimBinding {
	return OptimBinding{Param: nn.NewParameter(name, t.t), Tensor: t}
}

// BindParam binds a module-owned borncgo parameter.
func BindParam(p *Param) OptimBinding {
	return OptimBinding{Param: p}
}

// Optimizer wraps a borncgo optimizer over bound parameters. The backend is
// kept so Step can read the gradient map that the matching backward produced.
type Optimizer struct {
	bindings []OptimBinding
	inner    optim.Optimizer
	backend  tensor.Backend
}

func paramsOf(bindings []OptimBinding) []*Param {
	params := make([]*Param, len(bindings))
	for i, b := range bindings {
		params[i] = b.Param
	}
	return params
}

// SGD builds SGD over the bound parameters. weightDecay is L2.
func SGD(bindings []OptimBinding, lr, momentum, weightDecay float32) (*Optimizer, error) {
	if len(bindings) == 0 {
		return nil, fmt.Errorf("optimizer: no parameters")
	}
	be := backendForBorn(bindings[0].Param.Tensor().Device())
	return &Optimizer{
		bindings: bindings,
		inner:    optim.NewSGD(paramsOf(bindings), optim.SGDConfig{LR: lr, Momentum: momentum, WeightDecay: weightDecay}, be),
		backend:  be,
	}, nil
}

// Adam builds Adam over the bound parameters. weightDecay is decoupled (AdamW
// style) in the engine, so a non-zero value gives AdamW behavior.
func Adam(bindings []OptimBinding, lr, beta1, beta2, eps, weightDecay float32) (*Optimizer, error) {
	if len(bindings) == 0 {
		return nil, fmt.Errorf("optimizer: no parameters")
	}
	be := backendForBorn(bindings[0].Param.Tensor().Device())
	return &Optimizer{
		bindings: bindings,
		inner: optim.NewAdam(paramsOf(bindings), optim.AdamConfig{
			LR:          lr,
			Betas:       [2]float32{beta1, beta2},
			Eps:         eps,
			WeightDecay: weightDecay,
		}, be),
		backend: be,
	}, nil
}

// Step applies the update using the gradient map from the last Backward, then
// rebinds every raw tensor to its parameter's new storage.
func (o *Optimizer) Step() error {
	grads := lastGradsFor(o.backend)
	if grads == nil {
		return fmt.Errorf("optimizer: no gradients (call backward first)")
	}
	o.inner.Step(grads)
	for _, b := range o.bindings {
		if b.Tensor != nil {
			b.Tensor.t = b.Param.Tensor()
		}
	}
	return nil
}

// ZeroGrad clears the parameters' gradients.
func (o *Optimizer) ZeroGrad() {
	o.inner.ZeroGrad()
}

// ClipGradNorm scales the gradients from the last backward in place so their
// global L2 norm over the bound parameters is at most maxNorm, matching
// torch.nn.utils.clip_grad_norm_. It returns the norm before clipping. Call it
// after Backward and before Step.
func ClipGradNorm(bindings []OptimBinding, maxNorm float32) (float32, error) {
	if len(bindings) == 0 {
		return 0, fmt.Errorf("clip_grad_norm: no parameters")
	}
	be := bindings[0].Param.Tensor().Backend()
	grads := lastGradsFor(be)
	if grads == nil {
		return 0, fmt.Errorf("clip_grad_norm: no gradients (call backward first)")
	}
	gradOf := func(b OptimBinding) *tensor.RawTensor {
		return grads[b.Param.Tensor().Raw()]
	}
	// Norm and scaling run through backend ops under a paused tape so host
	// gradients are not read back and the bookkeeping ops never pollute the
	// next forward graph.
	tp := tapeOf(be)
	wasRecording := tp != nil && tp.IsRecording()
	if wasRecording {
		tp.StopRecording()
	}
	defer func() {
		if wasRecording {
			tp.StartRecording()
		}
	}()
	var total float64
	for _, b := range bindings {
		g := gradOf(b)
		if g == nil {
			continue
		}
		sq := be.Mul(g, g)
		sumRaw := be.Sum(sq)
		total += rawScalarFloat64(sumRaw)
	}
	norm := float32(math.Sqrt(total))
	if norm == 0 || norm <= maxNorm {
		return norm, nil
	}
	scale := float64(maxNorm / norm)
	replacements := make(map[*tensor.RawTensor]*tensor.RawTensor, len(bindings))
	for _, b := range bindings {
		key := b.Param.Tensor().Raw()
		g := grads[key]
		if g == nil {
			continue
		}
		scaled := be.MulScalar(g, scalarForDType(mlDTypeOf(g.DType()), scale))
		grads[key] = scaled
		replacements[g] = scaled
	}
	if len(replacements) > 0 {
		reg := registryFor(be)
		for _, tt := range liveLeavesFor(reg) {
			if tt.grad == nil {
				continue
			}
			if scaled, ok := replacements[tt.grad.t.Raw()]; ok {
				tt.grad = wrapRaw(be, scaled)
			}
		}
		for _, tt := range liveRetainedFor(reg) {
			if tt.grad == nil {
				continue
			}
			if scaled, ok := replacements[tt.grad.t.Raw()]; ok {
				tt.grad = wrapRaw(be, scaled)
			}
		}
	}
	return norm, nil
}

func rawScalarFloat64(raw *tensor.RawTensor) float64 {
	if raw == nil || raw.NumElements() == 0 {
		return 0
	}
	switch raw.DType() {
	case tensor.Float64:
		return raw.AsFloat64()[0]
	case tensor.Int32:
		return float64(raw.AsInt32()[0])
	case tensor.Int64:
		return float64(raw.AsInt64()[0])
	default:
		return float64(raw.AsFloat32()[0])
	}
}

func mlDTypeOf(dt tensor.DataType) DType {
	switch dt {
	case tensor.Float64:
		return Float64
	case tensor.Int32:
		return Int32
	case tensor.Int64:
		return Int64
	default:
		return Float32
	}
}

// LRSchedule computes a learning rate from a step, keeping scheduling as data
// rather than state on the optimizer. kind is one of:
//
//	constant: base
//	step:     base * gamma^(step/stepSize), with a = stepSize, b = gamma
//	cosine:   minLr + 0.5*(base-minLr)*(1+cos(pi*step/total)), a = total, b = minLr
//	warmup:   base * min(1, (step+1)/warmupSteps), with a = warmupSteps
func LRSchedule(kind string, base float32, step int, a, b float32) (float32, error) {
	switch kind {
	case "constant":
		return base, nil
	case "step":
		stepSize := int(a)
		gamma := b
		if stepSize <= 0 {
			return 0, fmt.Errorf("lr_schedule: step_size must be positive")
		}
		// Integer division, matching torch.optim.lr_scheduler.StepLR.
		exp := step / stepSize
		return base * float32(math.Pow(float64(gamma), float64(exp))), nil
	case "cosine":
		total := a
		minLr := b
		if total <= 0 {
			return 0, fmt.Errorf("lr_schedule: total_steps must be positive")
		}
		t := float64(step) / float64(total)
		if t > 1 {
			t = 1
		}
		return minLr + 0.5*(base-minLr)*(1+float32(math.Cos(math.Pi*t))), nil
	case "warmup":
		warmup := a
		if warmup <= 0 {
			return base, nil
		}
		if float32(step) >= warmup {
			return base, nil
		}
		return base * (float32(step) + 1) / warmup, nil
	default:
		return 0, fmt.Errorf("lr_schedule: unknown schedule %q", kind)
	}
}

// lrSetter is implemented by the engine optimizers (SGD, Adam) but is not part
// of the Optimizer interface, so it is reached by type assertion.
type lrSetter interface {
	SetLR(float32)
}

// SetLR updates the learning rate, for a schedule driven from blue.
func (o *Optimizer) SetLR(lr float32) {
	if s, ok := o.inner.(lrSetter); ok {
		s.SetLR(lr)
	}
}

// LR returns the current learning rate.
func (o *Optimizer) LR() float32 {
	return o.inner.GetLR()
}

// StateDict returns the optimizer's internal buffers (SGD momentum, Adam
// moments) as name to tensor views. The views share storage with the optimizer,
// so saving them with SaveState checkpoints the optimizer, and loading into the
// same views with LoadState restores it in place.
func (o *Optimizer) StateDict() map[string]*Tensor {
	inner := o.inner.StateDict()
	out := make(map[string]*Tensor, len(inner))
	for k, raw := range inner {
		out[k] = wrapRaw(o.backend, raw)
	}
	return out
}
