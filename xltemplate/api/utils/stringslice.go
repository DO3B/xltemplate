// Copyright 2020 The Kubernetes Authors.
// SPDX-License-Identifier: Apache-2.0

package utils

import "slices"

// StringSliceIndex returns the index of the str, else -1.
func StringSliceIndex(slice []string, str string) int {
	return slices.Index(slice, str)
}

// StringSliceContains returns true if the slice has the string.
func StringSliceContains(slice []string, str string) bool {
	return slices.Contains(slice, str)
}

// SameEndingSubSlice returns true if the slices end the same way, e.g.
// {"a", "b", "c"}, {"b", "c"} => true
// {"a", "b", "c"}, {"a", "b"} => false
// If one slice is empty and the other is not, return false.
func SameEndingSubSlice(shortest, longest []string) bool {
	if len(shortest) > len(longest) {
		longest, shortest = shortest, longest
	}

	diff := len(longest) - len(shortest)
	if len(shortest) == 0 {
		return diff == 0
	}

	for i, s := range slices.Backward(shortest) {
		if longest[i+diff] != s {
			return false
		}
	}

	return true
}
