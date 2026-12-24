package ui

import (
	"sync"
	"testing"
)

// While one folder window shows, asking again raises it and changes nothing.
func TestOnePanel(t *testing.T) {
	var mu sync.Mutex
	raised := 0
	raise := func() { raised++ }
	release, showing := make(chan struct{}), make(chan struct{})
	first := make(chan string)
	go func() {
		p, _ := onePanel(&mu, raise, func() (string, error) { close(showing); <-release; return "/music", nil })
		first <- p
	}()
	<-showing
	if p, err := onePanel(&mu, raise, func() (string, error) { t.Error("a second window"); return "/x", nil }); p != "" || err != nil || raised != 1 {
		t.Errorf("second: %q %v, raised %d", p, err, raised)
	}
	close(release)
	if p := <-first; p != "/music" {
		t.Errorf("first: %q", p)
	}
	if p, _ := onePanel(&mu, raise, func() (string, error) { return "/again", nil }); p != "/again" {
		t.Errorf("after: %q", p)
	}
}
