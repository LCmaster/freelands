package stage

import (
	"iter"
	"reflect"
	"slices"

	"github.com/google/uuid"
)

type EntityID = uuid.UUID

// Implementations must use a value receiver so value types satisfy Component.
type Component interface {
	ComponentName() string
}

type componentPool interface {
	deleteEntity(id EntityID)
	hasEntity(id EntityID) bool
	len() int
	eachID(yield func(EntityID) bool)
}

type typedPool[T Component] struct {
	data map[EntityID]*T
}

func newTypedPool[T Component]() *typedPool[T] {
	return &typedPool[T]{
		data: make(map[EntityID]*T),
	}
}

func (p *typedPool[T]) deleteEntity(id EntityID) {
	delete(p.data, id)
}

func (p *typedPool[T]) hasEntity(id EntityID) bool {
	_, ok := p.data[id]
	return ok
}

func (p *typedPool[T]) len() int {
	return len(p.data)
}

func (p *typedPool[T]) eachID(yield func(EntityID) bool) {
	for id := range p.data {
		if !yield(id) {
			return
		}
	}
}

type Store struct {
	entities map[EntityID]struct{}
	pools    map[reflect.Type]componentPool
}

func NewStore() *Store {
	return &Store{
		entities: make(map[EntityID]struct{}),
		pools:    make(map[reflect.Type]componentPool),
	}
}

func (s *Store) CreateEntity(id EntityID) EntityID {
	if id == uuid.Nil {
		id = uuid.New()
	}
	s.entities[id] = struct{}{}
	return id
}

func (s *Store) DestroyEntity(id EntityID) {
	delete(s.entities, id)
	for _, pool := range s.pools {
		pool.deleteEntity(id)
	}
}

func (s *Store) HasEntity(id EntityID) bool {
	_, ok := s.entities[id]
	return ok
}

func (s *Store) EntityCount() int {
	return len(s.entities)
}

func (s *Store) Entities() iter.Seq[EntityID] {
	return func(yield func(EntityID) bool) {
		for id := range s.entities {
			if !yield(id) {
				return
			}
		}
	}
}

func getOrCreatePool[T Component](s *Store) *typedPool[T] {
	t := reflect.TypeFor[T]()
	if raw, ok := s.pools[t]; ok {
		return raw.(*typedPool[T])
	}
	pool := newTypedPool[T]()
	s.pools[t] = pool
	return pool
}

func getPool[T Component](s *Store) (*typedPool[T], bool) {
	raw, ok := s.pools[reflect.TypeFor[T]()]
	if !ok {
		return nil, false
	}
	return raw.(*typedPool[T]), true
}

func Set[T Component](s *Store, id EntityID, comp T) *T {
	if _, exists := s.entities[id]; !exists {
		s.CreateEntity(id)
	}
	pool := getOrCreatePool[T](s)
	v := comp
	pool.data[id] = &v
	return &v
}

func Get[T Component](s *Store, id EntityID) (*T, bool) {
	pool, ok := getPool[T](s)
	if !ok {
		return nil, false
	}
	comp, ok := pool.data[id]
	return comp, ok
}

func Has[T Component](s *Store, id EntityID) bool {
	_, ok := Get[T](s, id)
	return ok
}

func Remove[T Component](s *Store, id EntityID) {
	if pool, ok := getPool[T](s); ok {
		delete(pool.data, id)
	}
}

type CompType struct {
	typ reflect.Type
}

func Comp[T Component]() CompType {
	return CompType{typ: reflect.TypeFor[T]()}
}

type Query struct {
	with    []reflect.Type
	without []reflect.Type
}

func NewQuery(with ...CompType) *Query {
	return (&Query{}).With(with...)
}

func (q *Query) With(types ...CompType) *Query {
	var baseWith, baseWithout []reflect.Type
	if q != nil {
		baseWith = q.with
		baseWithout = q.without
	}
	with := slices.Clone(baseWith)
	for _, ct := range types {
		if ct.typ != nil && !slices.Contains(with, ct.typ) {
			with = append(with, ct.typ)
		}
	}
	return &Query{
		with:    with,
		without: slices.Clone(baseWithout),
	}
}

func (q *Query) Without(types ...CompType) *Query {
	var baseWith, baseWithout []reflect.Type
	if q != nil {
		baseWith = q.with
		baseWithout = q.without
	}
	without := slices.Clone(baseWithout)
	for _, ct := range types {
		if ct.typ != nil && !slices.Contains(without, ct.typ) {
			without = append(without, ct.typ)
		}
	}
	return &Query{
		with:    slices.Clone(baseWith),
		without: without,
	}
}

func (q *Query) Iter(s *Store) iter.Seq[EntityID] {
	return func(yield func(EntityID) bool) {
		if s == nil {
			return
		}
		var with, without []reflect.Type
		if q != nil {
			with = q.with
			without = q.without
		}

		var driver componentPool
		driverIdx := -1
		for i, t := range with {
			p, ok := s.pools[t]
			if !ok || p.len() == 0 {
				return
			}
			if driver == nil || p.len() < driver.len() {
				driver = p
				driverIdx = i
			}
		}

		matches := func(id EntityID) bool {
			for i, t := range with {
				if i == driverIdx {
					continue
				}
				p, ok := s.pools[t]
				if !ok || !p.hasEntity(id) {
					return false
				}
			}
			for _, t := range without {
				if p, ok := s.pools[t]; ok && p.hasEntity(id) {
					return false
				}
			}
			return true
		}

		if driver != nil {
			driver.eachID(func(id EntityID) bool {
				if !matches(id) {
					return true
				}
				return yield(id)
			})
			return
		}

		for id := range s.entities {
			if !matches(id) {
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
