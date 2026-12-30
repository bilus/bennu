//go:build qudy || generate

package rewrite

import (
	"fmt"

	"github.com/bilus/bennu/internal/generator2/info"
)

//go:generate qudy -runtime -emit emitOutsideCapture -o call_qudy_gen.go call_qudy.go

// emitHandlerCall writes the rewritten handler around its witnessed
// method.
//
//	c.Inc
//
// becomes
//
//	livegen.On(lv, "Inc", livegen.Method[func(bennu.Ctx)](c.Inc))
//
// A handler of a field of the state gets the Ctx at the field, with the
// field as that Ctx's state.
//
//	livegen.On(lv.WithField("Left").Target(&b.Left), "Inc", livegen.Method[func(bennu.Ctx)](b.Left.Inc))
func emitHandlerCall(h info.HandlerAttribute, witnessed string) error {
	//`livegen.On(\
	if field, ok := h.Field(); ok {
		if err := emitPathCtx(h.Ctx().Name(), false, field.Path()); err != nil {
			return err
		}
		receiver := field.Expr().Value
		if field.IsPointer() {
			//`.Target(~receiver)\
		} else {
			//`.Target(&~receiver)\
		}
	} else {
		//`~{h.Ctx().Name()}\
	}
	//`, ~"{h.Method()}, ~witnessed)\
	return nil
}

// emitPathCtx writes the Ctx of the component at the end of a path that
// starts at ctx, one call for each step. It writes ctx in parentheses when
// parenthesized is set.
//
//	lv.WithField("Left")
//	(*&lv).WithField("Left")
func emitPathCtx(ctx string, parenthesized bool, path info.Path) error {
	if parenthesized {
		//`(~ctx)\
	} else {
		//`~ctx\
	}
	for _, s := range path.Steps() {
		switch s := s.(type) {
		case info.FieldStep:
			//`.WithField(~"{s.Name()})\
		default:
			return fmt.Errorf("internal error: a step of the kind %T has no call of the Ctx", s)
		}
	}
	return nil
}

func emitOutsideCapture(format string, args ...any) {
	panic(fmt.Sprintf("rewrite: output outside qudyCapture: "+format, args...))
}
