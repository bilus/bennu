//go:build qudy || generate

package emit

//go:generate qudy -emit w.emit -o actor_qudy_gen.go actor_qudy.go

// emitRef writes the Ref type of an actor with one method per handler, example:
//
//	type TallyRef struct {
//		PID  livegen.PID
//		Name string
//	}
//
//	func (actor_qd1 *Tally) Ref() TallyRef {
//		return TallyRef{PID: actor_qd1.PID()}
//	}
//
//	func (TallyRef) RefersTo(*Tally) {}
//
//	func (ref_qd1 TallyRef) Add(lv_qd2 bennu.Ctx, n_qd3 int) (int, error) {
//		return livegen.Call[int](lv_qd2, livegen.NewActorAddress[Tally](ref_qd1.PID, ref_qd1.Name), "Add", n_qd3)
//	}
//
// A handler without a result gets a second method, which does not wait:
//
//	func (ref_qd1 TallyRef) CastReset(lv_qd2 bennu.Ctx) error {
//		return livegen.Cast(lv_qd2, livegen.NewActorAddress[Tally](ref_qd1.PID, ref_qd1.Name), "Reset")
//	}
func (w *codeEmitter) emitRef(actor, ref, pid, name, refersTo string, methods []proxyMethod) {
	defer qudyScope()()
	self := qudyGensym("actor")
	//`
	//`// ~ref addresses the ~actor registered under ~name or, without a ~name, the process ~pid.
	//`type ~ref struct {
	//`	~pid  livegen.PID
	//`	~name string
	//`}
	//`
	//`// Ref returns the address of the actor's own process, zero before it runs.
	//`func (~self *~actor) Ref() ~ref {
	//`	return ~ref{~pid: ~{self}.~pid()}
	//`}
	//`
	//`// ~refersTo ties ~ref to the type ~actor, for bennu.Whereis.
	//`func (~ref) ~refersTo(*~actor) {}
	for _, m := range methods {
		//`
		switch {
		case m.reply != "":
			//`// ~{m.name} runs the handler ~{m.name} and returns its reply.
			//`func (~{m.receiver} ~ref) ~{m.name}(~{m.params}) (~{m.reply}, error) {
			//`	return livegen.Call[~{m.reply}](~{m.args})
			//`}
		case m.cast != "":
			//`// ~{m.name} runs the handler ~{m.name} and returns after it.
			//`func (~{m.receiver} ~ref) ~{m.name}(~{m.params}) error {
			//`	_, ~{m.err} := livegen.Call[any](~{m.args})
			//`	return ~{m.err}
			//`}
			//`
			//`// ~{m.cast} queues the handler ~{m.name} and returns before it runs.
			//`// An error on another node is logged there and not returned.
			//`func (~{m.receiver} ~ref) ~{m.cast}(~{m.params}) error {
			//`	return livegen.Cast(~{m.args})
			//`}
		default:
			//`// ~{m.name} runs the handler ~{m.name} and returns its error.
			//`func (~{m.receiver} ~ref) ~{m.name}(~{m.params}) error {
			//`	_, ~{m.err} := livegen.Call[any](~{m.args})
			//`	return ~{m.err}
			//`}
		}
	}
}

// emitTopic writes the Topic type of a topic interface with its Subscribe method and one method per handler, example:
//
//	type TallyEventsTopic struct {
//		Name string
//	}
//
//	func (topic_qd1 TallyEventsTopic) Subscribe(lv_qd2 bennu.Ctx, state_qd3 interface {
//		TallyEvents
//		livegen.HasActor
//	}) error {
//		return livegen.Subscribe[TallyEvents](lv_qd2, topic_qd1.Name, state_qd3)
//	}
//
//	func (topic_qd1 TallyEventsTopic) Added(lv_qd2 bennu.Ctx, total_qd3 int) error {
//		return livegen.Broadcast[TallyEvents](lv_qd2, topic_qd1.Name, "Added", total_qd3)
//	}
func (w *codeEmitter) emitTopic(iface, topic, ctx string, methods []proxyMethod) {
	defer qudyScope()()
	self, lv, state := qudyGensym("topic"), qudyGensym("lv"), qudyGensym("state")
	//`
	//`// ~topic addresses the ~iface topic at Name.
	//`type ~topic struct {
	//`	Name string
	//`}
	//`
	//`// Subscribe queues the topic's later calls for state, which embeds bennu.Actor.
	//`func (~self ~topic) Subscribe(~lv ~ctx, ~state interface {
	//`	~iface
	//`	livegen.HasActor
	//`}) error {
	//`	return livegen.Subscribe[~iface](~lv, ~{self}.Name, ~state)
	//`}
	for _, m := range methods {
		//`
		//`// ~{m.name} queues the method ~{m.name} for each subscriber.
		//`func (~{m.receiver} ~topic) ~{m.name}(~{m.params}) error {
		//`	return livegen.Broadcast[~iface](~{m.args})
		//`}
	}
}
