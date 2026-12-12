package reflector

import (
	"slices"

	"github.com/qrotux/wireleaf/apidoc"
)

// closeObjects returns a copy of n in which every object that does not set
// additionalProperties sets it to false. It never writes to n or to any node
// reachable from it, so a node shared with another tree stays as it is.
func closeObjects(n *apidoc.IRNode) *apidoc.IRNode {
	if n == nil {
		return nil
	}
	c := *n
	if c.Props != nil {
		c.Props = slices.Clone(n.Props)
		for i := range c.Props {
			c.Props[i].Schema = closeObjects(c.Props[i].Schema)
		}
	}
	c.Items = closeObjects(n.Items)
	c.Not = closeObjects(n.Not)
	c.AnyOf = closeAll(n.AnyOf)
	c.OneOf = closeAll(n.OneOf)
	c.AllOf = closeAll(n.AllOf)
	switch ap := n.AdditionalProperties.(type) {
	case nil:
		if n.Kind == apidoc.KindObject {
			c.AdditionalProperties = false
		}
	case *apidoc.IRNode:
		c.AdditionalProperties = closeObjects(ap)
	}
	return &c
}

func closeAll(ns []*apidoc.IRNode) []*apidoc.IRNode {
	if ns == nil {
		return nil
	}
	out := make([]*apidoc.IRNode, len(ns))
	for i, n := range ns {
		out[i] = closeObjects(n)
	}
	return out
}
