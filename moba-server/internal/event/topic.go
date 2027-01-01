package event

import (
	"slices"
	"sync"
)

type entry[Ev any] struct {
	id uint64
	fn func(Ev)
}

type Topic[Ev any] struct {
	mu     sync.RWMutex
	nextId uint64
	items  []entry[Ev]
}

func (t *Topic[Ev]) Sub(fn func(Ev)) func() {
	t.mu.Lock()
	t.nextId++
	id := t.nextId
	t.items = append(t.items, entry[Ev]{id: id, fn: fn})
	t.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			t.mu.Lock()
			defer t.mu.Unlock()

			t.items = slices.DeleteFunc(t.items, func(e entry[Ev]) bool {
				return e.id == id
			})
		})
	}
}

func (t *Topic[Ev]) Pub(ev Ev) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, e := range t.items {
		e.fn(ev)
	}
}
