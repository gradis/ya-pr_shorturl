// Package pool предоставляет типизированный пул объектов с автоматическим сбросом.
package pool

import "sync"

// Pool хранит объекты одного типа. Допускает конкурентное использование.
// После первого использования пул нельзя копировать.
type Pool[T interface{ Reset() }] struct {
	items sync.Pool
}

// New создаёт пул. Фабрика должна возвращать новый объект при каждом вызове.
func New[T interface{ Reset() }](factory func() T) *Pool[T] {
	return &Pool[T]{items: sync.Pool{New: func() any { return factory() }}}
}

// Get возвращает свободный объект или создаёт его с помощью фабрики.
func (p *Pool[T]) Get() T { return p.items.Get().(T) }

// Put сбрасывает объект и передаёт его пулу. После этого вызывающая
// сторона не должна обращаться к объекту до следующего получения из пула.
func (p *Pool[T]) Put(obj T) {
	obj.Reset()
	p.items.Put(obj)
}
