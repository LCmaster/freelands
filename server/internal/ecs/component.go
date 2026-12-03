package ecs

// Implementations must use a value receiver so value types satisfy Component.
type Component interface {
	ComponentName() string
}
