package ecs

type System[C any] interface {
	Name() string
	Tick(ctx C, dt float64)
}

type OrderOption[C any] func(*systemEntry[C])

func After[C any](deps ...System[C]) OrderOption[C] {
	return func(entry *systemEntry[C]) {
		for _, dep := range deps {
			if dep == nil {
				panic("ecs schedule: After dependency cannot be nil")
			}
			entry.after = append(entry.after, dep.Name())
		}
	}
}

func Before[C any](targets ...System[C]) OrderOption[C] {
	return func(entry *systemEntry[C]) {
		for _, target := range targets {
			if target == nil {
				panic("ecs schedule: Before target cannot be nil")
			}
			entry.before = append(entry.before, target.Name())
		}
	}
}
