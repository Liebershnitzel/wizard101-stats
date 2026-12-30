//go:build !windows

package update

import "errors"

func Resume() (string, error) { return "", nil }

func (h *handler) replace(staged, tag string) error {
	return errors.New("in-app updates require Windows")
}
