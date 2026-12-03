package ecs

import (
	"iter"
	"reflect"

	"github.com/google/uuid"
)

type EntityID = uuid.UUID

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
