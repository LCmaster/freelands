package ecs

import (
	"fmt"
	"slices"
	"strings"
)

type systemEntry[C any] struct {
	index  int
	sys    System[C]
	name   string
	after  []string
	before []string
}

type Schedule[C any] struct {
	entries []*systemEntry[C]
	byName  map[string]int
	order   []System[C]
	waves   [][]System[C]
	dirty   bool
	sealed  bool
}

func NewSchedule[C any]() *Schedule[C] {
	return &Schedule[C]{
		byName: make(map[string]int),
	}
}

func (s *Schedule[C]) Add(sys System[C], opts ...OrderOption[C]) {
	if s.sealed {
		panic("ecs schedule: cannot register systems after simulation has started")
	}
	if sys == nil {
		panic("ecs schedule: cannot register nil system")
	}
	name := sys.Name()
	if name == "" {
		panic("ecs schedule: system name cannot be empty")
	}
	if _, exists := s.byName[name]; exists {
		panic(fmt.Sprintf("ecs schedule: duplicate system %q", name))
	}

	entry := &systemEntry[C]{
		index: len(s.entries),
		sys:   sys,
		name:  name,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(entry)
		}
	}

	s.byName[name] = entry.index
	s.entries = append(s.entries, entry)
	s.dirty = true
}

func (s *Schedule[C]) build() {
	n := len(s.entries)
	adj := make([]map[int]struct{}, n)
	inDegree := make([]int, n)
	for i := range n {
		adj[i] = make(map[int]struct{})
	}

	addEdge := func(from, to int) {
		if from == to {
			panic(fmt.Sprintf("ecs schedule: system %q cannot depend on itself", s.entries[from].name))
		}
		if _, exists := adj[from][to]; !exists {
			adj[from][to] = struct{}{}
			inDegree[to]++
		}
	}

	for _, entry := range s.entries {
		for _, depName := range entry.after {
			depIdx, ok := s.byName[depName]
			if !ok {
				panic(fmt.Sprintf("ecs schedule: system %q references unregistered After dependency %q", entry.name, depName))
			}
			addEdge(depIdx, entry.index)
		}
		for _, targetName := range entry.before {
			targetIdx, ok := s.byName[targetName]
			if !ok {
				panic(fmt.Sprintf("ecs schedule: system %q references unregistered Before target %q", entry.name, targetName))
			}
			addEdge(entry.index, targetIdx)
		}
	}

	var ready []int
	for i := range n {
		if inDegree[i] == 0 {
			ready = append(ready, i)
		}
	}

	order := make([]System[C], 0, n)
	var waves [][]System[C]

	for len(ready) > 0 {
		slices.Sort(ready)
		wave := make([]System[C], 0, len(ready))
		var nextReady []int

		for _, idx := range ready {
			sys := s.entries[idx].sys
			order = append(order, sys)
			wave = append(wave, sys)

			for nextIdx := range adj[idx] {
				inDegree[nextIdx]--
				if inDegree[nextIdx] == 0 {
					nextReady = append(nextReady, nextIdx)
				}
			}
		}

		waves = append(waves, wave)
		ready = nextReady
	}

	if len(order) != n {
		var cyclic []string
		for i := range n {
			if inDegree[i] > 0 {
				cyclic = append(cyclic, s.entries[i].name)
			}
		}
		panic(fmt.Sprintf("ecs schedule: cycle detected involving systems: %s", strings.Join(cyclic, ", ")))
	}

	s.order = order
	s.waves = waves
	s.dirty = false
}

func (s *Schedule[C]) ensureBuilt() {
	if s.dirty {
		s.build()
	}
}

func (s *Schedule[C]) Seal() {
	s.ensureBuilt()
	s.sealed = true
}

func (s *Schedule[C]) Order() []string {
	s.ensureBuilt()
	out := make([]string, len(s.order))
	for i, sys := range s.order {
		out[i] = sys.Name()
	}
	return out
}

func (s *Schedule[C]) Describe() string {
	s.ensureBuilt()
	if len(s.waves) == 0 {
		return "(none)"
	}
	parts := make([]string, 0, len(s.waves))
	for _, wave := range s.waves {
		if len(wave) == 1 {
			parts = append(parts, wave[0].Name())
			continue
		}
		names := make([]string, len(wave))
		for i, sys := range wave {
			names[i] = sys.Name()
		}
		parts = append(parts, "["+strings.Join(names, ", ")+"]")
	}
	return strings.Join(parts, " -> ")
}

func (s *Schedule[C]) Tick(ctx C, dt float64) {
	s.ensureBuilt()
	for _, sys := range s.order {
		sys.Tick(ctx, dt)
	}
}
