package vm

import (
	"strings"
	"testing"

	"blue/compiler"
	"blue/consts"
	"blue/object"
)

// TestCallBuiltinConvertsPanicToError proves the builtin boundary turns a native
// panic into a blue error (so try/catch or the normal error path handles it)
// and leaves the value stack in a consistent state.
func TestCallBuiltinConvertsPanicToError(t *testing.T) {
	comp := compiler.New()
	if err := comp.Compile(parse("")); err != nil {
		t.Fatalf("compile empty program: %s", err)
	}
	vm := New(comp.Bytecode())

	builtin := &object.Builtin{
		Name: "boom",
		Fun: func(args ...object.Object) object.Object {
			panic("kaboom")
		},
	}
	// Mirror a call site: the callee sits below its arguments.
	if err := vm.push(builtin); err != nil {
		t.Fatal(err)
	}
	if err := vm.push(&object.Integer{Value: 1}); err != nil {
		t.Fatal(err)
	}

	err := vm.callBuiltin(builtin, 1)
	if err == nil {
		t.Fatal("expected the panic to surface as an error")
	}
	if !strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("error does not mention the panic: %s", err.Error())
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("error does not name the builtin: %s", err.Error())
	}
	if vm.sp != 0 {
		t.Fatalf("value stack not cleaned up after panic, sp=%d", vm.sp)
	}
}

func newTestVM(t *testing.T) *VM {
	t.Helper()
	comp := compiler.New()
	if err := comp.Compile(parse("")); err != nil {
		t.Fatal(err)
	}
	return New(comp.Bytecode())
}

func TestRangeOperatorRejectsHugeWidths(t *testing.T) {
	const maxInt64 = 9223372036854775807
	const minInt64 = -9223372036854775807

	for _, obj := range []object.Object{
		executeIntegerRangeOperator(minInt64, maxInt64),
		executeIntegerNonInclusiveRangeOperator(minInt64, maxInt64),
		executeIntegerRangeOperator(maxInt64, minInt64),
	} {
		errObj, ok := obj.(*object.Error)
		if !ok {
			t.Fatalf("huge range = %#+v, want error", obj)
		}
		if !strings.Contains(errObj.Message, "range too large") {
			t.Fatalf("range error = %q", errObj.Message)
		}
	}

	small, ok := executeIntegerRangeOperator(3, 5).(*object.List)
	if !ok || len(small.Elements) != 3 {
		t.Fatalf("small range = %#+v, want 3 elements", small)
	}
}

func TestRepeatOperatorsRejectBadCounts(t *testing.T) {
	runExpectVmError(t, `[1] * -1`, "list repeat count must be non-negative: -1")
	runExpectVmError(t, `[1] * 9223372036854775808`, "")
	runExpectVmError(t, `"a" * -1`, "string repeat count must be non-negative: -1")
	runExpectVmError(t, `"a" * 9223372036854775808`, "")
}

func TestRepeatOperatorsRejectOversizedAllocations(t *testing.T) {
	runExpectVmError(t, `[1] * 1000000001`, "list repeat too large")
	runExpectVmError(t, `"a" * 1000000001`, "string repeat too large")
}

func TestListIndexRejectsAutoExpandBeyondCap(t *testing.T) {
	vm := newTestVM(t)
	list := &object.List{Elements: []object.Object{object.NewInteger(1)}}
	if err := vm.push(list); err != nil {
		t.Fatal(err)
	}
	if err := vm.push(&object.Integer{Value: consts.MAX_LIST_ELEMS + 1}); err != nil {
		t.Fatal(err)
	}
	if err := vm.executeListIndexExpression(list, vm.stack[vm.sp-1]); err == nil {
		t.Fatal("expected index beyond auto-expand cap to error")
	} else if !strings.Contains(err.Error(), "list index too large") {
		t.Fatalf("error = %q", err.Error())
	}
	if len(list.Elements) != 1 {
		t.Fatalf("list grew to %d elements, want the read rejected before growth", len(list.Elements))
	}
}

func TestNegativeShiftIsAViewModelError(t *testing.T) {
	runExpectVmError(t, `1 << -1`, "negative shift count: -1")
	runExpectVmError(t, `8 >> -1`, "negative shift count: -1")
}

func TestBigNumberDivByZeroIsAViewModelError(t *testing.T) {
	runExpectVmError(t, `bigint("1") / bigint("0")`, "division by zero")
	runExpectVmError(t, `bigfloat(1) / bigfloat(0)`, "division by zero")
}

func TestSliceStepOverflowDoesNotPanic(t *testing.T) {
	if got := runInspect(t, `[1, 2, 3, 4][1..4..9223372036854775807]`); got != "[2]" {
		t.Errorf(`[1, 2, 3, 4][1..4..9223372036854775807] = %q, want %q`, got, "[2]")
	}
	if got := runInspect(t, `[1, 2, 3, 4][0..4..3]`); got != "[1, 4]" {
		t.Errorf(`[1, 2, 3, 4][0..4..3] = %q, want %q`, got, "[1, 4]")
	}
	if got := runInspect(t, `var s = {1, 2, 3, 4}; s[0..4..3]`); got == "" {
		t.Error("set stepped slice returned nothing")
	}
}

func TestApplyCallbackSafeConvertsPanicsToErrors(t *testing.T) {
	vm := newTestVM(t)
	panicking := &object.Closure{Fun: &object.CompiledFunction{Instructions: []byte{99, 0}}}

	result := vm.applyFunctionFastRecovered(panicking, nil)
	errObj, ok := result.(*object.Error)
	if !ok {
		t.Fatalf("applyFunctionFastRecovered = %#+v, want error", result)
	}
	if !strings.Contains(errObj.Message, "function panic") {
		t.Fatalf("error does not mention the panic: %q", errObj.Message)
	}
}

func TestListDestructorPastEndIsAViewModelError(t *testing.T) {
	runExpectVmError(t, `var [a, b] = [1]; b`, "OpGetListIndex index is greater than the length of the list")
}

func TestDunderCallbackErrorsAreCatchable(t *testing.T) {
	tests := []vmTestCase{
		{
			input: `fun make_obj() {
				var this = {};
				this.__neg = fun() {
					return error("neg failed");
				};
				return this;
			}
			var caught = "none";
			try {
				-make_obj();
			} catch (e) {
				caught = e;
			}
			caught`,
			expected: "neg failed",
		},
		{
			input: `fun make_obj() {
				var this = {};
				this.__neg = fun() {
					return 1 << -1;
				};
				return this;
			}
			var caught = "none";
			try {
				-make_obj();
			} catch (e) {
				caught = e;
			}
			caught`,
			expected: "negative shift count: -1",
		},
	}
	runVmTests(t, tests)
}

func TestRepeatBuiltinRejectsOversizedCounts(t *testing.T) {
	runExpectVmError(t, `repeat("a", -1)`, "count must be >=0")
	runExpectVmError(t, `repeat("a", 1000000001)`, "count too large")
	if got := runInspect(t, `repeat("ab", 2)`); got != "abab" {
		t.Errorf(`repeat("ab", 2) = %q, want %q`, got, "abab")
	}
}
