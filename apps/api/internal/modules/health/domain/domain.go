package domain

// Status of a single dependency as exposed to clients. It deliberately carries
// no error details (service-health spec: no internal details in responses).
type Status string

const (
	StatusOK          Status = "ok"
	StatusUnavailable Status = "unavailable"
)

// Report is the outcome of a readiness check, keyed by dependency name.
type Report struct {
	Checks map[string]Status
}

// Ready reports whether every dependency is available.
func (r Report) Ready() bool {
	if len(r.Checks) == 0 {
		return false
	}
	for _, s := range r.Checks {
		if s != StatusOK {
			return false
		}
	}
	return true
}
