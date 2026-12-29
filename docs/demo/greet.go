package greet

import "fmt"

// Hello greets name.
func Hello(name string) string {
	return fmt.Sprintf("Hello, %s!", name)
}

// Bye says goodbye to name.
func Bye(name string) string {
	return fmt.Sprintf("Bye, %s!", name)
}
