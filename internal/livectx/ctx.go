// Code generated from BOOK.org by make tangle. DO NOT EDIT.

// Package livectx holds the context a view's code receives, lv.
package livectx

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/bilus/bennu/pkg/bus"
)

// Ctx supplies callbacks with the context of the view's process.
type Ctx struct {
	context.Context

	connected bool

	// id is the component id, built by WithID and the path's steps.
	id ID

	// paths holds the text of the ids the current render builds.
	paths *strings.Builder

	// refs counts the refs of the page's streams.
	refs *int

	// warnings collects Warn calls until the next reset.
	warnings *warnings

	// targets holds the states the last render recorded by component id.
	targets *targets

	// actors runs the actors that Call and Cast reach; nil outside an engine.
	actors actorSystem //exhaustruct:optional

	// callTimeout bounds a call to an actor; zero stands for DefaultCallTimeout.
	callTimeout time.Duration //exhaustruct:optional

	// cause replaces the cause of each outgoing message.
	cause bus.Cause //exhaustruct:optional
}

// Connected reports whether a socket is open: false on the dead render, true on
// a join, in event handlers etc. Guard expensive side effects with it in OnMount.
func (c Ctx) Connected() bool { return c.connected }

// New creates a context for a dead render or a connected process.
func New(ctx context.Context, connected bool) Ctx { return newCtx(ctx, PageID(), connected) }

// Connect returns a connected copy of lv, with tables of its own.
func Connect(lv Ctx) Ctx {
	connected := WithActors(newCtx(lv.Context, lv.id, true), lv.actors)
	return connected.WithActorCallTimeout(lv.callTimeout)
}

// newCtx creates a context with fresh stream refs, warnings, targets and paths.
func newCtx(ctx context.Context, id ID, connected bool) Ctx {
	paths := &strings.Builder{}
	return Ctx{
		Context:   ctx,
		connected: connected,
		id:        ID{text: id.text, buf: paths},
		paths:     paths,
		refs:      new(int),
		warnings:  newWarnings(connected),
		targets:   newTargets(connected),
	}
}

// WithID returns the Ctx of the component at the path, qualified by the escaped id, as in Panel#x.
func (c Ctx) WithID(id string) Ctx {
	c.id = c.id.extend(func(b *strings.Builder) {
		b.WriteByte('#')
		writeEscaped(b, id, stepChars)
	})
	return c
}

// WithField returns the Ctx of the component at the field, a step of the path.
//
//	templ grid(lv bennu.Ctx, s *S) {
//		for _, r := range s.Rows {
//			<div key={ r.ID }>
//				for _, c := range r.Cells {
//					<i key={ c.ID }>@cell(lv, c)</i>
//				}
//			</div>
//		}
//	}
//
// The bennu CLI writes this call for each cell, whose id reads Rows[1].Cells[7]:
//
//	cellTree(lv.WithField("Rows").WithKey(_key1_5).WithField("Cells").WithKey(_key3_7), c)
func (c Ctx) WithField(name string) Ctx {
	dot := !c.id.IsEmpty()
	c.id = c.id.extend(func(b *strings.Builder) {
		if dot {
			b.WriteByte('.')
		}
		writeEscaped(b, name, stepChars)
	})
	return c
}

// WithCall returns the Ctx of the component at the method's result, a step of the path.
//
//	templ visible(lv bennu.Ctx, s *S) {
//		for _, c := range s.Visible() {
//			<i key={ c.ID }>@cell(lv, c)</i>
//		}
//	}
//
// The bennu CLI writes this call for each cell, whose id reads Visible()[3]:
//
//	cellTree(lv.WithCall("Visible").WithKey(_key1_5), c)
func (c Ctx) WithCall(name string) Ctx {
	dot := !c.id.IsEmpty()
	c.id = c.id.extend(func(b *strings.Builder) {
		if dot {
			b.WriteByte('.')
		}
		writeEscaped(b, name, stepChars)
		b.WriteString("()")
	})
	return c
}

// WithKey returns the Ctx of the component at the element with the key, a step of the path.
//
//	templ list(lv bennu.Ctx, l *L) {
//		for _, c := range *l {
//			<i key={ c.ID }>@cell(lv, c)</i>
//		}
//	}
//
// The keys transform declares the key, and the first key's id reads .[3]:
//
//	_key1_5 := c.ID
//	cellTree(lv.WithKey(_key1_5), c)
func (c Ctx) WithKey(key any) Ctx {
	first := c.id.IsEmpty()
	c.id = c.id.extend(func(b *strings.Builder) {
		if first {
			b.WriteByte('.')
		}
		b.WriteByte('[')
		writeKey(b, key)
		b.WriteByte(']')
	})
	return c
}

// Within returns lv as the Ctx of the component at id.
func Within(lv Ctx, id ID) Ctx {
	lv.id = id
	return lv
}

// resetPaths starts a new array for the ids of the next render.
func (c Ctx) resetPaths() {
	if c.paths != nil {
		c.paths.Reset()
	}
}

// ID returns the component id, the page's own for a Ctx without WithID.
func (c Ctx) ID() ID { return c.id }

// WithActorCallTimeout returns a copy of the Ctx whose calls to actors wait d for a reply.
// Zero restores DefaultCallTimeout; an earlier deadline of the Ctx still ends a call first.
func (c Ctx) WithActorCallTimeout(d time.Duration) Ctx {
	c.callTimeout = d
	return c
}

// WithContext returns a copy of the Ctx over ctx.
func (c Ctx) WithContext(ctx context.Context) Ctx {
	c.Context = ctx
	return c
}

// NextStreamRef returns the next ref of the page's streams, counted from zero.
func (c Ctx) NextStreamRef() string {
	if c.refs == nil {
		return ""
	}
	*c.refs++
	return strconv.Itoa(*c.refs - 1)
}
