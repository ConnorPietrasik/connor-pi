// SPDX-License-Identifier: MIT

package cli

// whenVertex returns the table rows of a provider this build does not have.
func whenVertex[T any](...T) []T { return nil }
