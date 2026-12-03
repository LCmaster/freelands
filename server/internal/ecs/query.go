package ecs

import (
	"iter"
	"reflect"
	"slices"
)

type filterNode interface {
	matches(s *Store, id EntityID) bool
}

type withNode struct {
	typ reflect.Type
}

func (n withNode) matches(s *Store, id EntityID) bool {
	p, ok := s.pools[n.typ]
	return ok && p.hasEntity(id)
}

type notNode struct {
	inner filterNode
}

func (n notNode) matches(s *Store, id EntityID) bool {
	return !n.inner.matches(s, id)
}

type andNode struct {
	children []filterNode
}

func (n andNode) matches(s *Store, id EntityID) bool {
	return matchesAll(s, id, n.children)
}

type orNode struct {
	children []filterNode
}

func (n orNode) matches(s *Store, id EntityID) bool {
	for _, child := range n.children {
		if child.matches(s, id) {
			return true
		}
	}
	return false
}

func matchesAll(s *Store, id EntityID, nodes []filterNode) bool {
	for _, node := range nodes {
		if !node.matches(s, id) {
			return false
		}
	}
	return true
}

type Filter struct {
	node filterNode
}

func Comp[T Component]() Filter {
	return Filter{node: withNode{typ: reflect.TypeFor[T]()}}
}

func And(filters ...Filter) Filter {
	var children []filterNode
	for _, f := range filters {
		if f.node == nil {
			continue
		}
		if a, ok := f.node.(andNode); ok {
			children = append(children, a.children...)
			continue
		}
		children = append(children, f.node)
	}
	switch len(children) {
	case 0:
		return Filter{}
	case 1:
		return Filter{node: children[0]}
	default:
		return Filter{node: andNode{children: children}}
	}
}

func Or(filters ...Filter) Filter {
	var children []filterNode
	for _, f := range filters {
		if f.node == nil {
			continue
		}
		if o, ok := f.node.(orNode); ok {
			children = append(children, o.children...)
			continue
		}
		children = append(children, f.node)
	}
	if len(children) == 1 {
		return Filter{node: children[0]}
	}
	return Filter{node: orNode{children: children}}
}

func Not(f Filter) Filter {
	if f.node == nil {
		return Filter{}
	}
	if n, ok := f.node.(notNode); ok {
		return Filter{node: n.inner}
	}
	return Filter{node: notNode{inner: f.node}}
}

func (f Filter) And(others ...Filter) Filter {
	return And(append([]Filter{f}, others...)...)
}

func (f Filter) Or(others ...Filter) Filter {
	return Or(append([]Filter{f}, others...)...)
}

func (f Filter) Not() Filter {
	return Not(f)
}

type Query struct {
	terms []filterNode
}

func NewQuery(filters ...Filter) *Query {
	q := &Query{}
	return q.With(filters...)
}

func flattenFilter(f Filter) []filterNode {
	if f.node == nil {
		return nil
	}
	if a, ok := f.node.(andNode); ok {
		return a.children
	}
	return []filterNode{f.node}
}

func (q *Query) With(filters ...Filter) *Query {
	var base []filterNode
	if q != nil {
		base = q.terms
	}
	terms := slices.Clone(base)
	for _, f := range filters {
		terms = append(terms, flattenFilter(f)...)
	}
	return &Query{terms: terms}
}

func (q *Query) Without(filters ...Filter) *Query {
	var base []filterNode
	if q != nil {
		base = q.terms
	}
	terms := slices.Clone(base)
	for _, f := range filters {
		neg := Not(f)
		if neg.node != nil {
			terms = append(terms, neg.node)
		}
	}
	return &Query{terms: terms}
}

func smallestPositivePool(s *Store, node filterNode) (componentPool, bool) {
	switch n := node.(type) {
	case withNode:
		p, ok := s.pools[n.typ]
		if !ok || p.len() == 0 {
			return nil, true
		}
		return p, true

	case andNode:
		var best componentPool
		hasBound := false
		for _, child := range n.children {
			p, bounded := smallestPositivePool(s, child)
			if !bounded {
				continue
			}
			if p == nil {
				return nil, true
			}
			if !hasBound || p.len() < best.len() {
				best = p
				hasBound = true
			}
		}
		return best, hasBound

	default:
		return nil, false
	}
}

func orBranchPools(s *Store, o orNode) ([]componentPool, int, bool) {
	var pools []componentPool
	seenPools := make(map[componentPool]struct{})
	total := 0

	for _, child := range o.children {
		p, bounded := smallestPositivePool(s, child)
		if !bounded {
			return nil, 0, false
		}
		if p == nil {
			continue
		}
		if _, dup := seenPools[p]; dup {
			continue
		}
		seenPools[p] = struct{}{}
		pools = append(pools, p)
		total += p.len()
	}
	return pools, total, true
}

func (q *Query) Iter(s *Store) iter.Seq[EntityID] {
	return func(yield func(EntityID) bool) {
		if s == nil {
			return
		}
		var terms []filterNode
		if q != nil {
			terms = q.terms
		}

		var driver componentPool
		driverTermIdx := -1
		for i, term := range terms {
			p, bounded := smallestPositivePool(s, term)
			if !bounded {
				continue
			}
			if p == nil {
				return
			}
			if driver == nil || p.len() < driver.len() {
				driver = p
				driverTermIdx = i
			}
		}

		if driver != nil {
			_, isPureWith := terms[driverTermIdx].(withNode)
			driver.eachID(func(id EntityID) bool {
				for i, term := range terms {
					if isPureWith && i == driverTermIdx {
						continue
					}
					if !term.matches(s, id) {
						return true
					}
				}
				return yield(id)
			})
			return
		}

		var bestUnion []componentPool
		bestUnionSize := 0
		hasUnion := false
		for _, term := range terms {
			o, ok := term.(orNode)
			if !ok {
				continue
			}
			pools, total, bounded := orBranchPools(s, o)
			if !bounded {
				continue
			}
			if len(pools) == 0 {
				return
			}
			if !hasUnion || total < bestUnionSize {
				bestUnion = pools
				bestUnionSize = total
				hasUnion = true
			}
		}

		if hasUnion {
			var seen map[EntityID]struct{}
			if len(bestUnion) > 1 {
				seen = make(map[EntityID]struct{}, bestUnionSize)
			}
			stopped := false
			for _, pool := range bestUnion {
				if stopped {
					return
				}
				pool.eachID(func(id EntityID) bool {
					if seen != nil {
						if _, ok := seen[id]; ok {
							return true
						}
						seen[id] = struct{}{}
					}
					if !matchesAll(s, id, terms) {
						return true
					}
					if !yield(id) {
						stopped = true
						return false
					}
					return true
				})
			}
			return
		}

		for id := range s.entities {
			if !matchesAll(s, id, terms) {
				continue
			}
			if !yield(id) {
				return
			}
		}
	}
}

func (q *Query) Collect(s *Store) []EntityID {
	var out []EntityID
	for id := range q.Iter(s) {
		out = append(out, id)
	}
	return out
}
