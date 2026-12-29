package clip

import "github.com/atotto/clipboard"

func read() (string, error)   { return clipboard.ReadAll() }
func write(text string) error { return clipboard.WriteAll(text) }
