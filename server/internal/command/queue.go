package command

type Queue struct {
	items []Command
}

func NewQueue() *Queue {
	return &Queue{}
}

func (q *Queue) Enqueue(cmd Command) {
	if cmd == nil {
		return
	}
	q.items = append(q.items, cmd)
}

func (q *Queue) Drain() []Command {
	if len(q.items) == 0 {
		return nil
	}
	batch := q.items
	q.items = nil
	return batch
}
