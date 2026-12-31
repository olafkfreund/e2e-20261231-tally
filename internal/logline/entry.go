// Package logline provides parsing and representation of web server access log entries.
package logline

import "time"

// Entry represents a single web server access log entry in the Combined Log Format,
// optionally followed by the request time in seconds.
type Entry struct {
	Time       time.Time
	Method     string
	Path       string
	HasPath    bool
	Status     int
	Size       uint64
	Seconds    float64
	HasSeconds bool
}
