//go:build !windows && !linux

package visualizer

import "errors"

func startCapture(_ bool) (Monitor, error) {
	return nil, errors.New("system output capture requires Linux or Windows")
}
