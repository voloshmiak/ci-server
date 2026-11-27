package core

import "strings"

func Greeting(name string) string {
	return "Hello, " + strings.TrimSpace(name) + "!"
}

func Sum(values ...int) int {
	total := 0
	for _, v := range values {
		total += v
	}
	return total
}
