package ui

// New returns a socket-backed UI implementation listening on socketPath,
// or on DefaultSocketPath when socketPath is empty.
func New(socketPath string) UI { return NewSocket(socketPath) }
