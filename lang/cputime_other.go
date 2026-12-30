//go:build !unix

package lang

import "time"

var started = time.Now()

// cpuSeconds: no processor clock here; the time since the start stands in.
func cpuSeconds() float64 { return time.Since(started).Seconds() }
