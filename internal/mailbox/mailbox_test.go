package mailbox_test

import (
	"runtime"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/bilus/bennu/internal/mailbox"
)

func TestMailbox_Put_neverWaits(t *testing.T) {
	box := mailbox.New[int]()
	for n := range 10_000 {
		if !box.Put(n) {
			t.Fatalf("Put(%d) = false; want true for an open mailbox", n)
		}
	}
	for want := range 10_000 {
		if got, ok := box.Take(nil); got != want || !ok {
			t.Fatalf("Take = %d, %v; want %d, the oldest message", got, ok, want)
		}
	}
}

func TestMailbox_Take_waitsForMessage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		box := mailbox.New[string]()
		took := make(chan string, 1)
		go func() {
			m, _ := box.Take(nil)
			took <- m
		}()
		synctest.Wait() // the reader waits
		box.Put("late")
		if got := <-took; got != "late" {
			t.Fatalf("Take = %q; want the message that came later", got)
		}
	})
}

func TestMailbox_Take_doneComesBeforeWaitingMessages(t *testing.T) {
	box := mailbox.New[int]()
	box.Put(1)
	done := make(chan struct{})
	close(done)
	if got, ok := box.Take(done); ok {
		t.Fatalf("Take after done = %d, true; want false", got)
	}
	if got, ok := box.Take(nil); got != 1 || !ok {
		t.Fatalf("the next Take = %d, %v; want the message that still waits", got, ok)
	}
}

func TestMailbox_Take_eachMessageOnceForManyReaders(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const readers, messages = 4, 1000
		box := mailbox.New[int]()
		var (
			mu   sync.Mutex
			seen = map[int]int{}
		)
		for range readers {
			go func() {
				for {
					m, ok := box.Take(nil)
					if !ok {
						return
					}
					mu.Lock()
					seen[m]++
					mu.Unlock()
				}
			}()
		}
		for n := range messages {
			go box.Put(n)
		}
		synctest.Wait()
		if len(seen) != messages {
			t.Errorf("the readers took %d messages; want %d", len(seen), messages)
		}
		for m, times := range seen {
			if times != 1 {
				t.Errorf("message %d was taken %d times", m, times)
			}
		}
		box.Close()
	})
}

func TestMailbox_Close_endsReaderAndRefusesMessages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		box := mailbox.New[int]()
		ended := make(chan bool, 1)
		go func() {
			_, ok := box.Take(nil)
			ended <- !ok
		}()
		synctest.Wait()
		box.Close()
		box.Close()
		if !<-ended {
			t.Error("Take in a closed mailbox returned a message")
		}
		if box.Put(1) {
			t.Error("Put after Close = true; want false")
		}
	})
}

func TestMailbox_Take_freesMemoryAfterLongQueue(t *testing.T) {
	box := mailbox.New[[128]byte]()
	before := heapBytes()
	for range 100_000 {
		box.Put([128]byte{})
	}
	for range 100_000 {
		box.Take(nil)
	}
	if kept := heapBytes() - before; kept > 1<<20 {
		t.Errorf("the empty mailbox keeps %d bytes of a queue of 12.8 MB", kept)
	}
	runtime.KeepAlive(box)
}

// heapBytes returns the bytes in use after a collection.
func heapBytes() int64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc) //nolint:gosec // far below the limit of int64
}
