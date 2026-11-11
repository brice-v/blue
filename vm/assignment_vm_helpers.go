package vm

import (
	"blue/object"
	"fmt"
	"os"
)

func (vm *VM) executeIndexSetOperator(indexable object.Object, index object.Object, rightValue object.Object, copyString bool) (object.Object, error) {
	if m, ok := indexable.(*object.Map); ok {
		return indexable, vm.executeMapIndexSetOperator(m, index, rightValue)
	} else if l, ok := indexable.(*object.List); ok {
		return indexable, vm.executeListIndexSetOperator(l, index, rightValue)
	} else if s, ok := indexable.(*object.Stringo); ok {
		return vm.executeStringIndexSetOperator(s, index, rightValue, copyString)
	} else if bs, ok := indexable.(*object.BlueStruct); ok {
		return indexable, vm.executeStructIndexSetOperator(bs, index, rightValue)
	} else if t, ok := indexable.(*object.Tensor); ok {
		return indexable, vm.executeTensorIndexSetOperator(t, index, rightValue)
	}
	return nil, fmt.Errorf("'%s' (%T) is not indexable", indexable.Inspect(), indexable)
}

func (vm *VM) executeTensorIndexSetOperator(t *object.Tensor, indx, rightValue object.Object) error {
	indexField, ok := indx.(*object.Stringo)
	if !ok {
		return fmt.Errorf("index operator not supported: TENSOR.%s", indx.Inspect())
	}
	fieldName := indexField.Value
	return t.Set(fieldName, rightValue)
}

func (vm *VM) executeStructIndexSetOperator(bs *object.BlueStruct, indx, rightValue object.Object) error {
	indexField, ok := indx.(*object.Stringo)
	if !ok {
		return fmt.Errorf("index operator not supported: BLUE_STRUCT.%s", indx.Inspect())
	}
	fieldName := indexField.Value
	orig, origIndex := bs.Get(fieldName)
	if orig == nil {
		return fmt.Errorf("field name `%s` not found on blue struct: %s", fieldName, bs.Inspect())
	}
	return bs.Set(origIndex, rightValue)
}

func (vm *VM) executeMapIndexSetOperator(m *object.Map, indx, rightValue object.Object) error {
	if m.IsEnvBuiltin {
		if indx.Type() != object.STRING_OBJ {
			return fmt.Errorf("ENV requires string key")
		}
		if rightValue.Type() != object.STRING_OBJ && rightValue.Type() != object.NULL_OBJ {
			return fmt.Errorf("ENV requires string value or null")
		}
		k := indx.(*object.Stringo).Value
		if rightValue == object.NULL {
			err := os.Unsetenv(k)
			if err != nil {
				return fmt.Errorf("ENV unset error: %s", err.Error())
			}
		} else {
			v := rightValue.(*object.Stringo).Value
			err := os.Setenv(k, v)
			if err != nil {
				return fmt.Errorf("ENV set error: %s", err.Error())
			}
		}
		object.BuiltinobjsList[object.EnvBuiltinobjsListIndex].Builtin.Obj = object.PopulateENVObj()
		if rightValue == object.NULL {
			return nil
		}
	} else {
		if ok := object.IsHashable(indx); !ok {
			return fmt.Errorf("unusable as a map key: %s", indx.Type())
		}
	}
	m.Set(indx, rightValue)
	return nil
}

func (vm *VM) executeListIndexSetOperator(l *object.List, indx, rightValue object.Object) error {
	idx, ok := indx.(*object.Integer)
	if !ok {
		return fmt.Errorf("cannot index list with %s", indx.Type())
	}
	indexInt := int(idx.Value)
	listLen := len(l.Elements)
	if indexInt > listLen || indexInt < 0 {
		return fmt.Errorf("index out of bounds: %d", idx.Value)
	}
	if indexInt == listLen {
		l.Elements = append(l.Elements, object.NULL)
	}
	l.Elements[indexInt] = rightValue
	return nil
}

func (vm *VM) executeStringIndexSetOperator(str *object.Stringo, indx, rightValue object.Object, copyString bool) (object.Object, error) {
	if rightValue.Type() != object.STRING_OBJ {
		return nil, fmt.Errorf("cannot assign %s to STRING", rightValue.Type())
	}
	if indx.Type() != object.INTEGER_OBJ {
		return nil, fmt.Errorf("cannot index string with %s", indx.Type())
	}
	if !copyString {
		return nil, fmt.Errorf("cannot assign to string through a nested index expression")
	}
	replacement := []rune(rightValue.(*object.Stringo).Value)
	if len(replacement) != 1 {
		return nil, fmt.Errorf("string index assignment value must be 1 character long. got=%d", len(replacement))
	}
	idx := indx.(*object.Integer).Value
	runes := []rune(str.Value)
	if idx < 0 || idx >= int64(len(runes)) {
		return nil, fmt.Errorf("index out of bounds: length=%d, index=%d", len(runes), idx)
	}
	runes[idx] = replacement[0]
	return object.NewString(string(runes)), nil
}
