// Package tray tracks a Windows notification icon across Explorer restarts.
package tray

// Identity is permanent. Changing it resets the user's notification preferences.
const Identity = "{68644711-6C5C-4D10-AE23-6EB498685CCA}"

type Operation int

const (
	Add Operation = iota
	Modify
	Delete
)

type Registration struct {
	registered bool
	legacy     bool
	failures   int
}

type Notify func(op Operation, useGUID bool) bool

// Ensure is called on the window thread. Explorer can broadcast TaskbarCreated
// more than once. Refresh an existing icon before trying to add it again.
func (r *Registration) Ensure(notify Notify) bool {
	if r.registered && notify(Modify, !r.legacy) {
		return true
	}
	if notify(Add, !r.legacy) || notify(Modify, !r.legacy) {
		r.registered = true
		r.failures = 0
		return true
	}
	r.failures++
	// Windows may reject our GUID after an unsigned exe moves. Give Explorer
	// time to start first. Once registered, keep a single identity until exit.
	if !r.registered && r.failures >= 3 && notify(Add, false) {
		r.registered = true
		r.legacy = true
		return true
	}
	return false
}

func (r *Registration) Close(notify Notify) {
	if r.registered {
		notify(Delete, !r.legacy)
	}
	*r = Registration{}
}
