package bennu

// LiveSession is a named group of an app's views, like live_session in Phoenix.
//
// It is called a session because its views share the session values of the page
// that the browser loaded first. A patch or redirect link to another view of the
// group starts that view over the open WebSocket with those values, without a new
// HTTP request. This skips the HTTP middleware and the WithSession function of
// that view. A link to another group loads the page over HTTP.
type LiveSession struct {
	app  App
	name string
}

// LiveSession returns the named group. App.Handler uses the default group, "".
func (app App) LiveSession(name string) LiveSession { return LiveSession{app: app, name: name} }
