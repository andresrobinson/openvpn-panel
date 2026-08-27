package main

import (
	"fmt"
	"os"
)

func main() {
	var user, pass string

	if len(os.Args) > 1 {
		data, err := os.ReadFile(os.Args[1])
		if err == nil {
			lines := splitLines(string(data))
			if len(lines) > 0 {
				user = lines[0]
			}
			if len(lines) > 1 {
				pass = lines[1]
			}
		}
	}

	if user == "" {
		user = os.Getenv("username")
	}
	if pass == "" {
		pass = os.Getenv("password")
	}

	if user == "" || pass == "" {
		fmt.Fprintln(os.Stderr, "AUTH_FAILED: missing credentials")
		os.Exit(1)
	}

	fmt.Fprintf(os.Stderr, "AUTH: %s\n", user)
	os.Exit(0)
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' || s[i] == '\r' {
			if i > start {
				lines = append(lines, s[start:i])
			}
			if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}