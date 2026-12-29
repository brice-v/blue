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
	type delivery struct {
		topic string
		subs  []*Subscriber
	}
	deliveries := make([]delivery, 0, len(topics))
	b.mut.RLock()
	for _, topic := range topics {
		if subs := b.topics[topic]; len(subs) > 0 {
			list := make([]*Subscriber, 0, len(subs))
			for _, s := range subs {
				list = append(list, s)
			}
			deliveries = append(deliveries, delivery{topic: topic, subs: list})
		}
	}
	b.mut.RUnlock()
	for _, d := range deliveries {
		for _, s := range d.subs {
			s.Signal(NewMessage(d.topic, msg))
		}
	}
}

func (b *Broker) BroadcastToAllTopics(msg Object) {
	type delivery struct {
		topic string
		subs  []*Subscriber
	}
	deliveries := make([]delivery, 0)
	b.mut.RLock()
	for topic, subs := range b.topics {
		list := make([]*Subscriber, 0, len(subs))
		for _, s := range subs {
			list = append(list, s)
		}
		deliveries = append(deliveries, delivery{topic: topic, subs: list})
	}
	b.mut.RUnlock()
	for _, d := range deliveries {
		for _, s := range d.subs {
			s.Signal(NewMessage(d.topic, msg))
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
	subs := b.topics[topic]
	list := make([]*Subscriber, 0, len(subs))
	for _, s := range subs {
		list = append(list, s)
	}
	b.mut.RUnlock()
	for _, s := range list {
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
