package object

import (
	"sync"
)

type Subscribers map[uint64]*Subscriber

type Broker struct {
	subscribers Subscribers
	topics      map[string]Subscribers
	mut         sync.RWMutex
}

func NewBroker() *Broker {
	return &Broker{
		subscribers: Subscribers{},
		topics:      map[string]Subscribers{},
	}
}

func (b *Broker) GetTotalSubscribers() int {
	b.mut.RLock()
	defer b.mut.RUnlock()
	return len(b.subscribers)
}

func (b *Broker) GetNumSubscribersForTopic(topic string) int {
	b.mut.RLock()
	defer b.mut.RUnlock()
	return len(b.topics[topic])
}

func (b *Broker) AddSubscriber(pid uint64) *Subscriber {
	b.mut.Lock()
	defer b.mut.Unlock()
	id, s := createNewSubscriber(pid)
	b.subscribers[id] = s
	return s
}

func (b *Broker) RemoveSubscriber(s *Subscriber) {
	b.mut.Lock()
	delete(b.subscribers, s.id)
	for _, topic := range s.topicsSnapshot() {
		delete(b.topics[topic], s.id)
		if len(b.topics[topic]) == 0 {
			delete(b.topics, topic)
		}
	}
	b.mut.Unlock()
	s.destruct()
}

func (b *Broker) Broadcast(msg Object, topics []string) {
	b.mut.RLock()
	defer b.mut.RUnlock()
	for _, topic := range topics {
		for _, s := range b.topics[topic] {
			s.Signal(NewMessage(topic, msg))
		}
	}
}

func (b *Broker) BroadcastToAllTopics(msg Object) {
	b.mut.RLock()
	defer b.mut.RUnlock()
	for topic := range b.topics {
		for _, s := range b.topics[topic] {
			s.Signal(NewMessage(topic, msg))
		}
	}
}

func (b *Broker) Subscribe(s *Subscriber, topic string) {
	b.mut.Lock()
	defer b.mut.Unlock()
	if b.topics[topic] == nil {
		b.topics[topic] = Subscribers{}
	}
	s.AddTopic(topic)
	b.topics[topic][s.id] = s
}

func (b *Broker) Unsubscribe(s *Subscriber, topic string) {
	b.mut.Lock()
	defer b.mut.Unlock()
	delete(b.topics[topic], s.id)
	if len(b.topics[topic]) == 0 {
		delete(b.topics, topic)
	}
	s.RemoveTopic(topic)
}

func (b *Broker) Publish(topic string, msg Object) {
	b.mut.RLock()
	defer b.mut.RUnlock()
	for _, s := range b.topics[topic] {
		s.Signal(NewMessage(topic, msg))
	}
}

func (b *Broker) Clear() {
	b.mut.Lock()
	subs := make([]*Subscriber, 0, len(b.subscribers))
	for _, s := range b.subscribers {
		subs = append(subs, s)
	}
	b.subscribers = Subscribers{}
	b.topics = map[string]Subscribers{}
	b.mut.Unlock()
	for _, s := range subs {
		s.destruct()
	}
}
