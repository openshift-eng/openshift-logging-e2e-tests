package random

import (
	"math/rand"
	"time"
)

// String returns a random string
func String() string {
	chars := "abcdefghijklmnopqrstuvwxyz0123456789"
	seed := rand.New(rand.NewSource(time.Now().UnixNano()))
	buffer := make([]byte, 8)
	for index := range buffer {
		buffer[index] = chars[seed.Intn(len(chars))]
	}
	return string(buffer)
}

// StringWithPrefix returns the prefix with a random string appended
func StringWithPrefix(prefix string) string {
	return prefix + String()
}
