// Package mobile is the entry point used by the Android app (built with gomobile bind).
package mobile

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"

	"lifeplanner/planner"
)

var (
	mu      sync.Mutex
	started int
)

// Start runs the web server on 127.0.0.1 (preferredPort, or a random free port when it is busy)
// and returns the port. dataDir is the app's private folder: database, avatars and the secret key live there.
// Calling it again returns the port of the running server.
func Start(dataDir string, preferredPort int) (int, error) {
	mu.Lock()
	defer mu.Unlock()
	if started != 0 {
		return started, nil
	}
	if err := os.Setenv("PLANNER_DATA_DIR", dataDir); err != nil {
		return 0, err
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", preferredPort))
	if err != nil {
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return 0, err
		}
	}
	app, err := planner.NewApp(planner.DBPath())
	if err != nil {
		ln.Close()
		return 0, err
	}
	srv := &http.Server{Handler: app.Handler()}
	go func() { _ = srv.Serve(ln) }()
	started = ln.Addr().(*net.TCPAddr).Port
	return started, nil
}
