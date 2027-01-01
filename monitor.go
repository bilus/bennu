// Code generated from BOOK.org by make tangle. DO NOT EDIT.

package bennu

import (
	"github.com/bilus/bennu/internal/effect"
	"github.com/bilus/bennu/internal/native"
)

// MonitorEvents holds the devtools handlers of a page's warnings and of its end.
type MonitorEvents = native.MonitorEvents

// Warning is one warning, as lv.Warn recorded it.
type Warning = effect.Warning

// Attr is one attribute of a Warning.
type Attr = effect.Attr

// CrashReport is the report of a process's crash.
type CrashReport = effect.CrashReport

// StackFrame is one frame of a crash report's stack.
type StackFrame = effect.StackFrame
