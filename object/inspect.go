package object

import (
	"strings"
)

type Inspector struct {
	seen map[Object]struct{}
}

func newInspector() *Inspector {
	return &Inspector{seen: make(map[Object]struct{})}
}

func (c *Inspector) enter(obj Object) bool {
	if _, ok := c.seen[obj]; ok {
		return false
	}
	c.seen[obj] = struct{}{}
	return true
}

func (c *Inspector) leave(obj Object) {
	delete(c.seen, obj)
}

func (c *Inspector) inspect(obj Object) string {
	var b strings.Builder
	c.write(&b, obj)
	return b.String()
}

func (c *Inspector) write(b *strings.Builder, obj Object) {
	if obj == nil {
		b.WriteString("null")
		return
	}

	switch x := obj.(type) {
	case *List:
		if !c.enter(x) {
			b.WriteString("[...]")
			return
		}
		defer c.leave(x)
		b.WriteByte('[')
		c.writeList(b, x.Elements)
		b.WriteByte(']')

	case *ListCompLiteral:
		if !c.enter(x) {
			b.WriteString("[...]")
			return
		}
		defer c.leave(x)
		b.WriteByte('[')
		c.writeList(b, x.Elements)
		b.WriteByte(']')

	case *Map:
		if !c.enter(x) {
			b.WriteString("{...:...}")
			return
		}
		defer c.leave(x)
		b.WriteByte('{')
		for i, k := range x.Pairs.Keys {
			if i > 0 {
				b.WriteString(", ")
			}
			pair, _ := x.Pairs.Get(k)
			c.write(b, pair.Key)
			b.WriteString(": ")
			c.write(b, pair.Value)
		}
		b.WriteByte('}')

	case *MapCompLiteral:
		if !c.enter(x) {
			b.WriteString("{...:...}")
			return
		}
		defer c.leave(x)
		b.WriteByte('{')
		for i, k := range x.Pairs.Keys {
			if i > 0 {
				b.WriteString(", ")
			}
			pair, _ := x.Pairs.Get(k)
			c.write(b, pair.Key)
			b.WriteString(": ")
			c.write(b, pair.Value)
		}
		b.WriteByte('}')

	case *Set:
		if !c.enter(x) {
			b.WriteString("{...}")
			return
		}
		defer c.leave(x)
		b.WriteByte('{')
		for i, k := range x.Elements.Keys {
			if i > 0 {
				b.WriteString(", ")
			}
			pair, _ := x.Elements.Get(k)
			c.write(b, pair.Value)
		}
		b.WriteByte('}')

	case *SetCompLiteral:
		if !c.enter(x) {
			b.WriteString("{...}")
			return
		}
		defer c.leave(x)
		b.WriteByte('{')
		i := 0
		for _, pair := range x.Elements {
			if i > 0 {
				b.WriteString(", ")
			}
			c.write(b, pair.Value)
			i++
		}
		b.WriteByte('}')

	case *BlueStruct:
		if !c.enter(x) {
			b.WriteString("@{...}")
			return
		}
		defer c.leave(x)
		b.WriteString("@{")
		for i, field := range x.Fields {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(field)
			b.WriteString(": ")
			c.write(b, x.Values[i])
		}
		b.WriteByte('}')

	case *DefaultArgs:
		if !c.enter(x) {
			b.WriteString("DefaultArgs{...}")
			return
		}
		defer c.leave(x)
		b.WriteString("DefaultArgs{")
		i := 0
		for k, v := range x.Value {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(k)
			b.WriteByte('=')
			c.write(b, v)
			i++
		}
		b.WriteByte('}')

	case *ReturnValue:
		c.write(b, x.Value)

	default:
		b.WriteString(obj.Inspect())
	}
}

func (c *Inspector) writeList(b *strings.Builder, elements []Object) {
	for i, e := range elements {
		if i > 0 {
			b.WriteString(", ")
		}
		c.write(b, e)
	}
}
