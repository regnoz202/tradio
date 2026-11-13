package engine

import "sync"

type EventKind string

const (
	EventAdded         EventKind = "added"
	EventStatusChanged EventKind = "status"
	EventProgress      EventKind = "progress"
	EventCompleted     EventKind = "completed"
	EventFailed        EventKind = "failed"
	EventRemoved       EventKind = "removed"
)

type Event struct {
	Kind     EventKind
	ID       DownloadID
	Download Snapshot
	Progress []Snapshot
}

type eventBus struct {
	mu     sync.Mutex
	nextID int
	subs   map[int]*subscriber
}

type subscriber struct {
	mu     sync.Mutex
	queue  []Event
	wake   chan struct{}
	out    chan Event
	closed chan struct{}
	once   sync.Once
}

func newEventBus() *eventBus {
	return &eventBus{subs: make(map[int]*subscriber)}
}

func (b *eventBus) subscribe() (<-chan Event, func()) {
	sub := &subscriber{wake: make(chan struct{}, 1), out: make(chan Event), closed: make(chan struct{})}
	b.mu.Lock()
	b.nextID++
	id := b.nextID
	b.subs[id] = sub
	b.mu.Unlock()
	go sub.pump()
	return sub.out, func() {
		b.mu.Lock()
		delete(b.subs, id)
		b.mu.Unlock()
		sub.close()
	}
}

func (b *eventBus) publish(e Event) {
	b.mu.Lock()
	subs := make([]*subscriber, 0, len(b.subs))
	for _, s := range b.subs {
		subs = append(subs, s)
	}
	b.mu.Unlock()
	for _, s := range subs {
		s.enqueue(e)
	}
}

func (b *eventBus) closeAll() {
	b.mu.Lock()
	subs := b.subs
	b.subs = make(map[int]*subscriber)
	b.mu.Unlock()
	for _, s := range subs {
		s.close()
	}
}

func (s *subscriber) enqueue(e Event) {
	s.mu.Lock()
	last := len(s.queue) - 1
	if e.Kind == EventProgress && last >= 0 && s.queue[last].Kind == EventProgress {
		s.queue[last] = e
	} else {
		s.queue = append(s.queue, e)
	}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *subscriber) close() {
	s.once.Do(func() { close(s.closed) })
}

func (s *subscriber) pump() {
	defer close(s.out)
	for {
		s.mu.Lock()
		if len(s.queue) == 0 {
			s.mu.Unlock()
			select {
			case <-s.wake:
				continue
			case <-s.closed:
				return
			}
		}
		next := s.queue[0]
		s.queue = s.queue[1:]
		s.mu.Unlock()
		select {
		case s.out <- next:
		case <-s.closed:
			return
		}
	}
}
