package main

import "time"

// A short spell without the sign is normal: a laptop waking from sleep often
// checks in before its Wi-Fi is back. So the first failure is logged as Info,
// and only one lasting outageWarn (of time awake) is sent as a warning.
const outageWarn = 2 * time.Minute

// outage tracks one run of failed check-ins.
type outage struct {
	since  time.Time // when the run began; zero while the sign answers
	warned bool      // the run has been reported as a warning
}

// fail records a failed check-in at now. It says whether this one begins a
// run, and whether the run has just lasted long enough to warn about.
func (o *outage) fail(now time.Time) (begins, warn bool) {
	if o.since.IsZero() {
		o.since, o.warned = now, false
		return true, false
	}
	if !o.warned && now.Sub(o.since) >= outageWarn {
		o.warned = true
		return false, true
	}
	return false, false
}

// end records an answer at now and says how long the run lasted (0 if there
// was none).
func (o *outage) end(now time.Time) time.Duration {
	if o.since.IsZero() {
		return 0
	}
	d := now.Sub(o.since)
	*o = outage{}
	return d
}

// lasted is how long the run had gone on at now.
func (o *outage) lasted(now time.Time) time.Duration { return now.Sub(o.since) }
