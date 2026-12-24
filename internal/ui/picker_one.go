package ui

import "sync"

// onePanel runs show unless one is already running, in which case it calls
// raise (to bring that one forward) and returns as cancelled: "".
func onePanel(mu *sync.Mutex, raise func(), show func() (string, error)) (string, error) {
	if !mu.TryLock() {
		raise()
		return "", nil
	}
	defer mu.Unlock()
	return show()
}
