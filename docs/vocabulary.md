# Vocabulary

Terms of development mode, one per line. The book's vocabulary, book/VOCABULARY.org, widens its entries process, message, effect, reply, join and channel for them.

- development mode: the App's mode, switched on by WithDevelopment, in which the socket accepts the development channel's join, each page process has the development channel's topic as the destination of its warnings and as its monitor, and the layout loads the overlay.
- development channel: the Phoenix channel on the topic live-templ:dev, which the overlay joins; its process is the development process.
- process: a goroutine with a mailbox that runs an interpreter, one message at a time; the native engine keeps one per topic of a connection.
- interpreter: a process's behaviour, which handles one message and returns its effects and whether the process has ended; the page interpreter runs a live page, and the development interpreter runs the development channel.
- page process: the process of one open page, holding its state.
- development process: the development channel's process, spawned by the overlay's join; it answers the overlay and pushes the warnings and the crash reports of the connection's page processes.
- client event: a message with a component's event from the browser, for a page process or the development process.
- server event: a message from another process of the connection, with the sender's topic and a payload: a page process's warnings, or a down message.
- down message: the payload of a server event that tells a monitor that a process ended; it holds the crash report after a crash.
- Cast: the effect that sends a payload to the process at a topic of the same connection; the native engine delivers it as a server event, after the sender's reply.
- Ack: the effect that the translation writes as an ok phx_reply with an empty response.
- destination: the topic that gets a page process's warnings, set by WithWarningsTo: the development channel's topic in development mode, and none otherwise, so a warning goes to the log alone.
- warning: a text with attributes that page code or the library records through lv.Warn, with the component's id and the caller's file and line; it always goes to the server's log, and a page process sends its warnings to their destination.
- crash report: the description of a crash, which a Crash effect, a down message and a crash push carry: the phase (join or event), the event's name and values, the error's text, the stack frames of a panic, and the state; an app frame is a stack frame of the main module, and a library frame is any other.
- monitor: a topic that a process tells when it ends: the native engine sends each monitor with a running process a server event with a down message.
- push: an effect with an event name and a payload that answers no request; the development process returns the pushes warnings and crash, and the pump writes each as a frame on the channel's topic under its join ref.
- reply: a process's effects under the ids of the message they answer, the item of the outbox; the translation turns it into frames, a phx_reply among them.
- mailbox: a process's queue of messages, drained by its goroutine one message at a time.
- outbox: the connection's queue of replies, which the pump, writeReplies, writes as frames.
- socket: the page's WebSocket connection; the read loop of serveSocket reads its frames, and the read loop and the pump write frames to it.
- native engine: the package native, which runs each process as a goroutine with a mailbox; ergo is the planned alternative.
- engine: the package engine, a node's page registry, which boots a page's interpreter for a join.
- page topic: the topic lv:<id> of a page's channel.
- overlay: the script live-templ-dev.js with its UI: it joins the development channel and shows the badge, the warnings panel and the crash panel with its Refresh link.
