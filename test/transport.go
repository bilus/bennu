package test

import (
	"bytes"
	"sync"
)

// Transport joins the apps of one test as if each ran in its own process.
//
// Give each app a bus.Network over its own Transport: the first from
// NewTransport, the others from Peer. A broadcast in one app then reaches the
// others inside the broadcasting call.
type Transport struct {
	hub *hub
}

// NewTransport returns a transport with no peers.
func NewTransport() *Transport {
	return &Transport{hub: &hub{mu: sync.Mutex{}, lastID: 0, subscriptions: map[string]map[int]subscription{}}}
}

// Peer returns another transport that exchanges payloads with b and b's other peers.
func (b *Transport) Peer() *Transport { return &Transport{hub: b.hub} }

// Publish delivers a copy of the payload to the subject's subscriptions of b's peers.
func (b *Transport) Publish(subject string, payload []byte) error {
	b.hub.mu.Lock()
	var deliveries []func([]byte)
	for _, s := range b.hub.subscriptions[subject] {
		if s.owner != b {
			deliveries = append(deliveries, s.deliver)
		}
	}
	b.hub.mu.Unlock()
	for _, deliver := range deliveries {
		deliver(bytes.Clone(payload))
	}
	return nil
}

// Subscribe passes deliver the payloads that b's peers publish to the subject, until unsubscribe.
func (b *Transport) Subscribe(subject string, deliver func(payload []byte)) (unsubscribe func(), err error) {
	h := b.hub
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lastID++
	id := h.lastID
	if h.subscriptions[subject] == nil {
		h.subscriptions[subject] = map[int]subscription{}
	}
	h.subscriptions[subject][id] = subscription{owner: b, deliver: deliver}
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.subscriptions[subject], id)
	}, nil
}

// hub holds the subscriptions of a transport and its peers.
type hub struct {
	mu     sync.Mutex
	lastID int
	// subscriptions holds, per subject, the deliveries that the transports asked for.
	subscriptions map[string]map[int]subscription
}

// subscription is one transport's request for the payloads of a subject.
type subscription struct {
	owner   *Transport
	deliver func([]byte)
}
