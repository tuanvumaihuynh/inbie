package config

import (
	"fmt"
	"slices"
)

// Severity says whether a problem stops the config from loading.
type Severity string

const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Problem is something wrong in config.toml, at a 1-based line and column. Line is 0
// when the problem has no place in the file.
type Problem struct {
	Severity Severity
	Line     int
	Column   int
	Message  string
}

func (p Problem) String() string {
	if p.Line == 0 {
		return fmt.Sprintf("%s: %s", p.Severity, p.Message)
	}

	return fmt.Sprintf("%d:%d: %s: %s", p.Line, p.Column, p.Severity, p.Message)
}

// HasError reports whether any problem is an error.
func HasError(problems []Problem) bool {
	return slices.ContainsFunc(problems, func(p Problem) bool {
		return p.Severity == SeverityError
	})
}
