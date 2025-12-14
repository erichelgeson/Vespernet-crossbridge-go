// VesperNet PPP Bridge
// Copyright (C) 2025 Christian "fogWraith" Bergman
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License, or
// (at your option) any later version.

package modem

import (
	"math/rand"
	"time"
)

func init() {
	rand.Seed(time.Now().UnixNano())
}

// randomInt returns a random int in range [0, n)
func randomInt(n int) int {
	if n <= 0 {
		return 0
	}
	return rand.Intn(n)
}

// randomFloat returns a random float64 in range [0.0, 1.0)
func randomFloat() float64 {
	return rand.Float64()
}

// randomChoice returns a random element from a slice
func randomChoice(choices []string) string {
	if len(choices) == 0 {
		return ""
	}
	return choices[rand.Intn(len(choices))]
}
