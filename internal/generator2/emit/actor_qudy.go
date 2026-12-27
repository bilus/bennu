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
func (w *codeEmitter) emitRef(actor string, methods []proxyMethod) {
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

// emitTopic writes the Topic type of a topic interface with its Subscribe method and one method per handler, example:
//
//	type TallyEventsTopic struct {
//		Name string
//	}
//
//	func (topic TallyEventsTopic) Subscribe(lv bennu.Ctx, state interface {
//		TallyEvents
//		livegen.HasActor
//	}) error {
//		return livegen.Subscribe[TallyEvents](lv, topic.Name, state)
//	}
//
//	func (topic TallyEventsTopic) Added(lv bennu.Ctx, total int) (int, error) {
//		return livegen.Broadcast[TallyEvents](lv, topic.Name, "Added", total)
//	}
func (w *codeEmitter) emitTopic(iface, ctx string, methods []proxyMethod) {
	topic := iface + "Topic"
	//`
	//`// ~topic addresses the ~iface topic at Name.
	//`type ~topic struct {
	//`	Name string
	//`}
	//`
	//`// Subscribe queues the topic's later calls for state, which embeds bennu.Actor.
	//`func (topic ~topic) Subscribe(lv ~ctx, state interface {
	//`	~iface
	//`	livegen.HasActor
	//`}) error {
	//`	return livegen.Subscribe[~iface](lv, topic.Name, state)
	//`}
	for _, m := range methods {
		//`
		//`// ~{m.name} queues the method ~{m.name} for each subscriber and returns how many took it.
		//`func (topic ~topic) ~{m.name}(~{m.params}) (int, error) {
		//`	return livegen.Broadcast[~iface](~{m.args})
		//`}
	}
}
