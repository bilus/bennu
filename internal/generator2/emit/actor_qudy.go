//go:build qudy || generate

package emit

//go:generate qudy -emit w.emit -o actor_qudy_gen.go actor_qudy.go

// emitRef writes the Ref type of an actor with one method per handler, example:
//
//	type TallyRef struct {
//		Key string
//	}
//
//	func (ref TallyRef) Add(lv bennu.Ctx, n int) (int, error) {
//		return livegen.Call[Tally, int](lv, ref.Key, "Add", n)
//	}
func (w *codeEmitter) emitRef(actor string, methods []refMethod) {
	ref := actor + "Ref"
	//`
	//`// ~ref addresses the ~actor actor at Key.
	//`type ~ref struct {
	//`	Key string
	//`}
	for _, m := range methods {
		//`
		switch {
		case m.queued:
			//`// ~{m.name} queues the handler ~{m.name} and returns before it runs.
			//`func (ref ~ref) ~{m.name}(~{m.params}) error {
			//`	return livegen.Send[~actor](~{m.args})
			//`}
		case m.reply != "":
			//`// ~{m.name} runs the handler ~{m.name} and returns its reply.
			//`func (ref ~ref) ~{m.name}(~{m.params}) (~{m.reply}, error) {
			//`	return livegen.Call[~actor, ~{m.reply}](~{m.args})
			//`}
		default:
			//`// ~{m.name} runs the handler ~{m.name} and returns its error.
			//`func (ref ~ref) ~{m.name}(~{m.params}) error {
			//`	_, err := livegen.Call[~actor, any](~{m.args})
			//`	return err
			//`}
		}
	}
}
