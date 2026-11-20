package object

import (
	"sync"
)

type Subscriber struct {
	id       uint64              // id of subscriber
	messages chan *Message       // messages channel
	topics   map[string]struct{} // topics it is subscribed to.
	active   bool                // if given subscriber is active

	mutex sync.RWMutex // guards topics and active

	// done is closed once by destruct. messages must never be closed:
	// Signal would race into a send on a closed channel.
	done      chan struct{}
	closeOnce sync.Once
}

func createNewSubscriber(pid uint64) (uint64, *Subscriber) {
	return pid, &Subscriber{
		id:       pid,
		messages: make(chan *Message),
		topics:   map[string]struct{}{},
		active:   true,
		done:     make(chan struct{}),
	}
}

func (s *Subscriber) AddTopic(topic string) {
	// add topic to the subscriber
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.topics[topic] = struct{}{}
}

func (s *Subscriber) RemoveTopic(topic string) {
	// remove topic from the subscriber
	s.mutex.Lock()
	defer s.mutex.Unlock()
	delete(s.topics, topic)
}

// Topics returns a snapshot of the subscriber's topics.
func (s *Subscriber) Topics() []string {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	topics := make([]string, 0, len(s.topics))
	for topic := range s.topics {
		topics = append(topics, topic)
	}
	return topics
}

func (s *Subscriber) destruct() {
	// destructor for subscriber.
	s.closeOnce.Do(func() { close(s.done) })
	s.mutex.Lock()
	s.active = false
	s.mutex.Unlock()
}

func (s *Subscriber) Signal(msg *Message) {
	// Gets the message from the channel, dropping it if the subscriber
	// was destructed first.
	select {
	case s.messages <- msg:
	case <-s.done:
	}
}

func (s *Subscriber) PollMessage() Object {
	// Listens to the message channel, prints once received.
	select {
	case msg := <-s.messages:
		mapObj := NewOrderedMap[string, Object]()
		mapObj.Set("topic", &Stringo{Value: msg.getTopic()})
		mapObj.Set("msg", msg.getMessage())
		return CreateMapObjectForGoMap(*mapObj)
	case <-s.done:
		return newError("`recv` error: subscriber channel was closed")
	}
}
