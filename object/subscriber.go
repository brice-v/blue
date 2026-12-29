package object

import (
	"sync"
	"sync/atomic"
)

const subscriberMessageBuffer = 64

type Subscriber struct {
	id         uint64
	messages   chan *Message
	topics     map[string]struct{}
	active     bool
	activeFlag atomic.Bool
	mutex      sync.Mutex
	done       chan struct{}
	closeOnce  sync.Once
}

func createNewSubscriber(pid uint64) (uint64, *Subscriber) {
	s := &Subscriber{
		id:       pid,
		messages: make(chan *Message, subscriberMessageBuffer),
		topics:   map[string]struct{}{},
		active:   true,
		done:     make(chan struct{}),
	}
	s.activeFlag.Store(true)
	return pid, s
}

func (s *Subscriber) AddTopic(topic string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.topics[topic] = struct{}{}
}

func (s *Subscriber) RemoveTopic(topic string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	delete(s.topics, topic)
}

func (s *Subscriber) topicsSnapshot() []string {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	topics := make([]string, 0, len(s.topics))
	for topic := range s.topics {
		topics = append(topics, topic)
	}
	return topics
}

func (s *Subscriber) destruct() {
	s.closeOnce.Do(func() {
		s.activeFlag.Store(false)
		s.mutex.Lock()
		s.active = false
		s.mutex.Unlock()
		close(s.done)
	})
}

func (s *Subscriber) Signal(msg *Message) {
	select {
	case <-s.done:
		return
	default:
	}
	if !s.activeFlag.Load() {
		return
	}
	select {
	case s.messages <- msg:
	default:
	}
}

func (s *Subscriber) PollMessage() Object {
	select {
	case <-s.done:
		return newError("`recv` error: subscriber is closed")
	default:
	}
	select {
	case msg := <-s.messages:
		m := NewMapWithSize(2)
		m.SetStrKey("topic", &Stringo{Value: msg.getTopic()})
		m.SetStrKey("msg", msg.getMessage())
		return m
	case <-s.done:
		return newError("`recv` error: subscriber is closed")
	}
}
