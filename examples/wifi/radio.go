package wifi

import "errors"

// Network is a network that a scan found.
type Network struct {
	SSID   string // empty if it hides its name
	Signal int    // dBm: -30 is very strong, -90 very weak
	Secure bool   // needs a password
}

// State is what a Radio is doing.
type State uint8

const (
	Disconnected State = iota
	Connecting
	Connected
	Reconnecting // the network got lost; trying to get it back
	Failed       // the radio stopped working
)

// Status is what a Radio tells about its connection.
type Status struct {
	State       State
	SSID        string
	IP, Gateway string // while Connected
}

// Radio is Wi-Fi as this app needs it.
//
// Scan, Connect, Disconnect, Signal and Test may take many seconds. The app
// calls them on a goroutine of its own, one at a time, and never while it
// draws.
type Radio interface {
	// Scan looks for networks. The first call starts the radio.
	Scan() ([]Network, error)
	// Connect joins a network and gets an IP address. The password is empty
	// if there is none.
	Connect(ssid, password string) error
	Disconnect() error
	// Signal returns the present network's strength in dBm.
	Signal() (int, error)
	// Test uses the connection, and returns a line about how that went.
	Test() (string, error)

	// Status doesn't wait for anything. Any goroutine may call it.
	Status() Status
	// OnChange sets the function to call after Status changed. It may be
	// called on any goroutine and must not wait or call the Radio.
	OnChange(func())
}

// Errors that Connect returns when it knows the reason.
var (
	ErrPassword  = errors.New("wrong password")
	ErrNotFound  = errors.New("network not found")
	ErrNoAddress = errors.New("no IP address")
)

// explain says what went wrong in words for the person at the screen.
func explain(err error) string {
	switch {
	case errors.Is(err, ErrPassword):
		return "That didn't work. Is the password right?"
	case errors.Is(err, ErrNotFound):
		return "The network is out of reach."
	case errors.Is(err, ErrNoAddress):
		return "The network gave out no IP address."
	}
	return "Something went wrong: " + err.Error()
}
