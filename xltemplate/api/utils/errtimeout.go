// Copyright 2020 The Kubernetes Authors.
// SPDX-License-Identifier: Apache-2.0

package utils

import (
	"errors"
	"fmt"
	"time"
)

type timeoutError struct {
	duration time.Duration
	cmd      string
}

// NewErrTimeOut returns a timeout error describing the command and duration elapsed.
func NewErrTimeOut(d time.Duration, c string) error {
	return &timeoutError{duration: d, cmd: c}
}

func (e *timeoutError) Error() string {
	return fmt.Sprintf("hit %s timeout running '%s'", e.duration, e.cmd)
}

// IsErrTimeout reports whether err or any error in its chain is a timeout error.
func IsErrTimeout(err error) bool {
	e := &timeoutError{}
	return errors.As(err, &e)
}
