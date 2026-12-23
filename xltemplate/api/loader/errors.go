// Copyright 2022 The Kubernetes Authors.
// SPDX-License-Identifier: Apache-2.0

package loader

import "sigs.k8s.io/kustomize/kyaml/errors"

var (
	// ErrHTTP is returned when an HTTP fetch responds with a non-2xx status code.
	ErrHTTP = errors.Errorf("HTTP Error")
	// ErrRtNotDir is returned when a loader root does not resolve to a valid directory.
	ErrRtNotDir = errors.Errorf("must build at directory")
)
