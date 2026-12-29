package bus_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/bilus/bennu/pkg/bus"
	"github.com/bilus/bennu/test"
)

type parcel struct {
	ID int
	To string
}

var (
	news = bus.TopicAddress{Type: "shop.News", Name: "n1"}
	// params holds the parameters of a topic's methods Added(int64), Shipped(*parcel, []string) and Closed().
	params = map[string][]reflect.Type{
		"Added":   {reflect.TypeFor[int64]()},
		"Shipped": {reflect.TypeFor[*parcel](), reflect.TypeFor[[]string]()},
		"Closed":  {},
	}
)

// twoBuses returns two network buses on one transport, as two processes of an application have them.
func twoBuses() (here, there bus.Bus) {
	transport := test.NewTransport()
	return bus.Network(transport), bus.Network(transport.Peer())
}

// received subscribes b to the topic and returns the messages that arrive.
func received(t *testing.T, b bus.Bus, at bus.TopicAddress) *[]bus.Message {
	t.Helper()
	var got []bus.Message
	if _, err := b.Subscribe(bus.NewTopic(at, params), func(m bus.Message) { got = append(got, m) }); err != nil {
		t.Fatal(err)
	}
	return &got
}

func TestNetwork_argumentsArriveWithParameterTypes(t *testing.T) {
	here, there := twoBuses()
	atHere, atThere := received(t, here, news), received(t, there, news)
	sent := []bus.Message{
		{Name: "Added", Args: []any{5}},
		{Name: "Shipped", Args: []any{parcel{ID: 7, To: "Oslo"}, []string{"fragile"}}},
		{Name: "Closed", Args: nil},
	}
	for _, m := range sent {
		if err := here.Publish(news, m); err != nil {
			t.Fatal(err)
		}
	}
	want := []bus.Message{
		{Name: "Added", Args: []any{int64(5)}},
		{Name: "Shipped", Args: []any{&parcel{ID: 7, To: "Oslo"}, []string{"fragile"}}},
		{Name: "Closed", Args: []any{}},
	}
	if !reflect.DeepEqual(*atThere, want) {
		t.Fatalf("the other process received %#v; want %#v", *atThere, want)
	}
	if len(*atHere) != 0 {
		t.Fatalf("the publishing process received its own messages: %v", *atHere)
	}
}

func TestNetwork_messageReachesItsTopicAlone(t *testing.T) {
	here, there := twoBuses()
	atNews := received(t, there, news)
	atSameName := received(t, there, bus.TopicAddress{Type: "shop.Alerts", Name: "n1"})
	atSameType := received(t, there, bus.TopicAddress{Type: "shop.News", Name: "n2"})
	if err := here.Publish(news, bus.Message{Name: "Closed", Args: nil}); err != nil {
		t.Fatal(err)
	}
	if len(*atNews) != 1 || len(*atSameName) != 0 || len(*atSameType) != 0 {
		t.Fatalf("the topics received %d, %d and %d messages; want 1, 0 and 0", len(*atNews), len(*atSameName), len(*atSameType))
	}
}

func TestNetwork_dropsMessageThatDoesNotFitItsMethod(t *testing.T) {
	here, there := twoBuses()
	got := received(t, there, news)
	misfits := []bus.Message{
		{Name: "Removed", Args: []any{5}},
		{Name: "Added", Args: []any{5, 6}},
		{Name: "Added", Args: nil},
		{Name: "Added", Args: []any{"five"}},
	}
	for _, m := range misfits {
		if err := here.Publish(news, m); err != nil {
			t.Fatal(err)
		}
	}
	if err := here.Publish(news, bus.Message{Name: "Added", Args: []any{1}}); err != nil {
		t.Fatal(err)
	}
	if want := []bus.Message{{Name: "Added", Args: []any{int64(1)}}}; !reflect.DeepEqual(*got, want) {
		t.Fatalf("the other process received %#v; want the fitting message alone", *got)
	}
}

func TestNetwork_Publish_errorOnArgumentWithoutJSONForm(t *testing.T) {
	here, there := twoBuses()
	got := received(t, there, news)
	err := here.Publish(news, bus.Message{Name: "Added", Args: []any{1, make(chan int)}})
	if err == nil || !strings.Contains(err.Error(), "encode Added: argument 2") {
		t.Fatalf("Publish = %v; want an error that names the second argument of Added", err)
	}
	if len(*got) != 0 {
		t.Fatalf("the other process received %v", *got)
	}
}

func TestNetwork_Subscribe_unsubscribeEndsDelivery(t *testing.T) {
	here, there := twoBuses()
	var got []bus.Message
	unsubscribe, err := there.Subscribe(bus.NewTopic(news, params), func(m bus.Message) { got = append(got, m) })
	if err != nil {
		t.Fatal(err)
	}
	unsubscribe()
	if err := here.Publish(news, bus.Message{Name: "Closed", Args: nil}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("the ended subscription received %v", got)
	}
}

func TestLocal_reachesNoSubscriberAndTakesAnyArgument(t *testing.T) {
	local := bus.Local()
	got := received(t, local, news)
	if err := local.Publish(news, bus.Message{Name: "Added", Args: []any{make(chan int)}}); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 0 {
		t.Fatalf("the local bus delivered %v; the engine delivers inside one process by itself", *got)
	}
}

func TestTopic_Params_keepsWhatNewTopicGot(t *testing.T) {
	given := map[string][]reflect.Type{"Added": {reflect.TypeFor[int64]()}}
	topic := bus.NewTopic(news, given)
	given["Added"][0] = reflect.TypeFor[string]()
	delete(given, "Added")
	types, ok := topic.Params("Added")
	if !ok || len(types) != 1 || types[0] != reflect.TypeFor[int64]() {
		t.Fatalf("Params(Added) = %v, %v; want the int64 that NewTopic got", types, ok)
	}
	types[0] = reflect.TypeFor[string]()
	if again, _ := topic.Params("Added"); again[0] != reflect.TypeFor[int64]() {
		t.Fatalf("a change of the returned types reached the topic: %v", again)
	}
	if _, ok := topic.Params("Removed"); ok || topic.Address() != news {
		t.Fatalf("Params(Removed) ok = %v at %v; want false at %v", ok, topic.Address(), news)
	}
}
