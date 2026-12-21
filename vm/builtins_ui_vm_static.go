//go:build static

package vm

import (
	"blue/object"
)

// getUIStdBuiltin for static builds. Static builds drop all GUI
// dependencies (see object/std_ui_static.go), so nothing resolves here.
func getUIStdBuiltin(name string, vm *VM) *object.Builtin {
	return nil
}
