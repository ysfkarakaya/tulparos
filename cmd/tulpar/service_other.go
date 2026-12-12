//go:build !windows

package main

import "context"

func runMaybeAsService(_ string, _ func(ctx context.Context) error) (bool, error) {
	return false, nil
}
