package engine

import "github.com/waypointmu/gtfparser2/v2/lang"

// Budget limits what a script, or all scripts of a lane, may use (DBG-60).
type Budget = lang.Budget

// JailLimits is what each world jail may use (JAIL-13).
type JailLimits = lang.JailLimits

// SetJailLimits is the application's limit for every jail, in place of the
// defaults (50 lines a second, and lang.DefaultJailLimits' budgets).
func (e *Engine) SetJailLimits(l JailLimits) { e.in.SetJailLimits(l) }

// SetLaneBudget is the application's limit for every script of a lane. A Host
// with LongRun(elapsed) bool (lang.LongRunHost) is asked about long runs.
func (e *Engine) SetLaneBudget(lane string, b Budget) { e.in.SetLaneBudget(lane, b) }
