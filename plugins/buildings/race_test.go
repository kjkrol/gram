//go:build race

package buildings_test

// the sweep of houses walked into takes over ten times as long under the race detector
const raced = true
