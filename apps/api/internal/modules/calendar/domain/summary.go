package domain

// Summary of a period's scheduled records (calendar-summary spec): records
// and their revenue split into finished and upcoming (IsFinished), people
// with a finished record out of everyone booked in the period.
type Summary struct {
	Records Split
	// Revenue in minor units.
	Revenue Split
	People  PeopleSplit
}

// Split of records into finished and upcoming ones.
type Split struct{ Finished, Upcoming int64 }

// PeopleSplit: unique people with a finished record (done) and with any
// scheduled record of the period (planned); Finished <= Planned.
type PeopleSplit struct{ Finished, Planned int }
