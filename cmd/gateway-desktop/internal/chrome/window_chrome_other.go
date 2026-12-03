//go:build !darwin

package chrome

func ConfigureWindowChrome() func() { return func() {} }
