package ml

import (
	"fmt"

	"blue/borncgo/tensor"
)

type crossEntropyOpBackend interface {
	CrossEntropy(logits, targets *tensor.RawTensor) *tensor.RawTensor
}

// crossEntropyBackend runs the backend's fused mean cross-entropy when it has
// one. The engine's autodiff backend records a single CrossEntropyOp so the
// backward stays a single formula instead of a chain of log-softmax ops.
func crossEntropyBackend(logits, target *Tensor) (out *Tensor, used bool, err error) {
	cb, ok := logits.be.(crossEntropyOpBackend)
	if !ok {
		return nil, false, nil
	}
	if logits.dtype != Float32 && logits.dtype != Float64 {
		return nil, false, nil
	}
	func() {
		defer recoverAsError(&err)
		targetRaw := target.contig().Raw()
		if targetRaw.DType() != tensor.Int32 {
			targetRaw = logits.be.Cast(targetRaw, tensor.Int32)
		}
		raw := cb.CrossEntropy(logits.contig().Raw(), targetRaw)
		if raw == nil {
			err = fmt.Errorf("cross_entropy: backend produced no output")
			return
		}
		out = wrapRaw(logits.be, raw)
	}()
	return out, true, err
}

// CrossEntropy is the mean cross-entropy over logits [batch, classes] and
// integer targets [batch]. It is the default-reduction case of CrossEntropyWith,
// so there is one implementation.
func CrossEntropy(logits, target *Tensor) (*Tensor, error) {
	return CrossEntropyWith(logits, target, CrossEntropyOpts{Reduction: "mean"})
}

// CrossEntropyGrad returns the gradient of the mean cross-entropy loss with
// respect to the logits: (softmax(logits) - onehot(target)) / batch.
//
// It is the seed a compiled backward needs for a classification model: the
// compiled graph is the model's forward (logits), so the loss lives outside it
// and its gradient is supplied here. The value is computed on the real backend
// and is not recorded on the tape, so it can be passed to Compiled.Backward
// without disturbing eager bookkeeping.
func CrossEntropyGrad(logits, target *Tensor) (*Tensor, error) {
	shape := logits.Shape()
	if len(shape) != 2 {
		return nil, fmt.Errorf("cross_entropy_grad: logits must be 2D, got %v", shape)
	}
	batch, classes := shape[0], shape[1]

	// Compute under no-grad so the seed's own ops never land on the tape.
	was := SetGradEnabled(false)
	defer SetGradEnabled(was)

	probs, err := Softmax(logits, 1)
	if err != nil {
		return nil, err
	}
	raw := probs.Raw()
	if logits.Device() == CPU {
		if err := subtractTargetsCPU(raw, target, batch, classes); err != nil {
			return nil, err
		}
	} else {
		oneHot, err := oneHotForTargets(raw.DType(), logits.be.Device(), logits.be, target, classes)
		if err != nil {
			return nil, err
		}
		raw = logits.be.Sub(raw, oneHot)
	}
	var scale any = float32(1) / float32(batch)
	if raw.DType() == tensor.Float64 {
		scale = 1 / float64(batch)
	}
	return wrapRaw(logits.be, logits.be.MulScalar(raw, scale)), nil
}

// subtractTargetsCPU subtracts one from each row's target column directly in
// the probability buffer, avoiding a full host one-hot matrix and upload.
func subtractTargetsCPU(probsRaw *tensor.RawTensor, target *Tensor, batch, classes int) error {
	targetRaw := target.ContiguousRaw()
	n := min(batch, targetRaw.NumElements())
	subtract := func(i, c int) error {
		if c < 0 || c >= classes {
			return fmt.Errorf("cross_entropy_grad: target %d out of range for %d classes", c, classes)
		}
		idx := i*classes + c
		switch probsRaw.DType() {
		case tensor.Float32:
			probsRaw.AsFloat32()[idx] -= 1
		case tensor.Float64:
			probsRaw.AsFloat64()[idx] -= 1
		default:
			return fmt.Errorf("cross_entropy_grad: unsupported logits dtype %s", probsRaw.DType())
		}
		return nil
	}
	switch targetRaw.DType() {
	case tensor.Float32:
		for i, v := range targetRaw.AsFloat32()[:n] {
			if err := subtract(i, int(v)); err != nil {
				return err
			}
		}
	case tensor.Float64:
		for i, v := range targetRaw.AsFloat64()[:n] {
			if err := subtract(i, int(v)); err != nil {
				return err
			}
		}
	case tensor.Int32:
		for i, v := range targetRaw.AsInt32()[:n] {
			if err := subtract(i, int(v)); err != nil {
				return err
			}
		}
	case tensor.Int64:
		for i, v := range targetRaw.AsInt64()[:n] {
			if err := subtract(i, int(v)); err != nil {
				return err
			}
		}
	case tensor.Uint8:
		for i, v := range targetRaw.AsUint8()[:n] {
			if err := subtract(i, int(v)); err != nil {
				return err
			}
		}
	case tensor.Bool:
		for i, v := range targetRaw.AsBool()[:n] {
			c := 0
			if v {
				c = 1
			}
			if err := subtract(i, c); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("cross_entropy_grad: unsupported target dtype %s", targetRaw.DType())
	}
	return nil
}

// oneHotForTargets builds the target one-hot matrix on device by embedding rows
// of an identity matrix, so only classes*classes scalars are initialised on the
// host and the batch never crosses the bus.
func oneHotForTargets(dtype tensor.DataType, device tensor.Device, be tensor.Backend, target *Tensor, classes int) (*tensor.RawTensor, error) {
	identity, err := tensor.NewRaw(tensor.Shape{classes, classes}, dtype, device)
	if err != nil {
		return nil, err
	}
	switch dtype {
	case tensor.Float32:
		d := identity.AsFloat32()
		for i := range classes {
			d[i*classes+i] = 1
		}
	case tensor.Float64:
		d := identity.AsFloat64()
		for i := range classes {
			d[i*classes+i] = 1
		}
	default:
		return nil, fmt.Errorf("cross_entropy_grad: unsupported logits dtype %s", dtype)
	}
	idx := target.ContiguousRaw()
	if idx.DType() != tensor.Int32 {
		idx = be.Cast(idx, tensor.Int32)
	}
	idx = be.Reshape(idx, tensor.Shape{idx.NumElements()})
	return be.Embedding(identity, idx), nil
}

// MSE is composed from ops rather than borncgo's nn.MSELoss, because that loss
// reads its input data and rebinds the result, which breaks the tape. Mean of
// (pred - target)^2 stays differentiable.
func MSE(pred, target *Tensor) (*Tensor, error) {
	diff, err := Sub(pred, target)
	if err != nil {
		return nil, err
	}
	sq, err := Mul(diff, diff)
	if err != nil {
		return nil, err
	}
	return Mean(sq, nil, false)
}
