//go:build !windows

package instance

// macOS keeps its existing launch behaviour.
type Guard struct{}

func Acquire() *Guard        { return &Guard{} }
func (*Guard) Listen(func()) {}
func (*Guard) Close()        {}
