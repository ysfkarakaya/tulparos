//go:build !windows

package installer

import "errors"

func scheduleWindowsSelfCleanup(_ string) error {
	return errors.New("windows self-cleanup is only used on Windows")
}
