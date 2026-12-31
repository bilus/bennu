// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package bennu

import (
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/event"
	"github.com/bilus/bennu/internal/eventlog"
)

// Down is the payload a monitor receives when a process it watches ends.
type Down = event.Down

// Warnings is the payload a monitor receives with a process's warnings.
type Warnings = event.Warnings

// Event is a monitor's payload for one handled event of a page or an actor.
type Event = eventlog.Loggable

// Warning is one warning, as lv.Warn recorded it.
type Warning = effect.Warning

// Attr is one attribute of a Warning.
type Attr = effect.Attr

// CrashReport is the report of a process's crash, which a Down may carry.
type CrashReport = effect.CrashReport

// StackFrame is one frame of a crash report's stack.
type StackFrame = effect.StackFrame
