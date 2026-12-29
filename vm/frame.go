package vm

import (
	"blue/code"
	"blue/object"
	"maps"
)

type Frame struct {
	cl *object.Closure
	ip int
	bp int

	// opPos is the offset of the opcode currently being executed
	opPos int

	deferFuns []*object.Closure

	// per-frame context
	inTry         bool
	inCatch       bool
	catchError    string
	finallyStack  []int
	pendingReturn bool
	returnValue   object.Object
	// methodCallPending marks that the previous OpIndex pushed a callable
	// plus its receiver, so the next OpCall takes one extra argument.
	methodCallPending bool
	// last node position for error trace
	callerLastNodePos int
	specialParams     map[object.NameIndexKey]map[object.NameIndexKey]object.Object
}

func snapshotSpecialParams(fn *object.CompiledFunction) map[object.NameIndexKey]map[object.NameIndexKey]object.Object {
	if fn == nil || fn.SpecialFunctionParameters == nil {
		return nil
	}
	var src map[object.NameIndexKey]map[object.NameIndexKey]object.Object
	fn.WithSpecialFunctionParameters(func(m map[object.NameIndexKey]map[object.NameIndexKey]object.Object) {
		src = m
	})
	if src == nil {
		return nil
	}
	dst := make(map[object.NameIndexKey]map[object.NameIndexKey]object.Object, len(src))
	for k, v := range src {
		inner := make(map[object.NameIndexKey]object.Object, len(v))
		maps.Copy(inner, v)
		dst[k] = inner
	}
	return dst
}

func (f *Frame) Clone() *Frame {
	if f == nil {
		return nil
	}
	objs := make([]object.Object, 1+len(f.deferFuns))
	objs[0] = f.cl
	for i, df := range f.deferFuns {
		objs[i+1] = df
	}
	cloned := object.CloneSlice(objs)
	var newDeferFuns []*object.Closure
	if f.deferFuns != nil {
		newDeferFuns = make([]*object.Closure, len(f.deferFuns))
		for i := range f.deferFuns {
			newDeferFuns[i] = cloned[i+1].(*object.Closure)
		}
	}
	var newFinallyStack []int
	if len(f.finallyStack) > 0 {
		newFinallyStack = append([]int(nil), f.finallyStack...)
	}
	return &Frame{
		cl:                cloned[0].(*object.Closure),
		ip:                f.ip,
		bp:                f.bp,
		opPos:             f.opPos,
		deferFuns:         newDeferFuns,
		inTry:             f.inTry,
		inCatch:           f.inCatch,
		catchError:        f.catchError,
		finallyStack:      newFinallyStack,
		pendingReturn:     f.pendingReturn,
		returnValue:       f.returnValue,
		callerLastNodePos: f.callerLastNodePos,
		specialParams:     cloneSnapshot(f.specialParams),
	}
}

func cloneSnapshot(src map[object.NameIndexKey]map[object.NameIndexKey]object.Object) map[object.NameIndexKey]map[object.NameIndexKey]object.Object {
	if src == nil {
		return nil
	}
	dst := make(map[object.NameIndexKey]map[object.NameIndexKey]object.Object, len(src))
	for k, v := range src {
		inner := make(map[object.NameIndexKey]object.Object, len(v))
		maps.Copy(inner, v)
		dst[k] = inner
	}
	return dst
}

func NewFrame(fn *object.Closure, bp int) *Frame {
	return &Frame{cl: fn, ip: -1, opPos: -1, bp: bp, callerLastNodePos: -1, specialParams: snapshotSpecialParams(fn.Fun)}
}

// emptyMainClosure is the read-only sentinel closure installed as frames[0]
// by applyFunctionFast* and Clone: it carries no instructions and never
// gains special function parameters, so every caller can share one value.
var emptyMainClosure = &object.Closure{Fun: &object.CompiledFunction{Instructions: code.Instructions{}}}

func (f *Frame) Instructions() code.Instructions {
	return f.cl.Fun.Instructions
}

func (f *Frame) PushDeferFun(cl *object.Closure) {
	f.deferFuns = append(f.deferFuns, cl)
}

func (f *Frame) PopDeferFun() *object.Closure {
	if f.deferFuns == nil {
		return nil
	}
	if len(f.deferFuns) < 1 {
		return nil
	}
	deferFun := f.deferFuns[0]
	copy(f.deferFuns, f.deferFuns[1:])
	last := len(f.deferFuns) - 1
	f.deferFuns[last] = nil
	f.deferFuns = f.deferFuns[:last]
	return deferFun
}
