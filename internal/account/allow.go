package account

import (
	"net/http"
	"time"
)

// Refusal is why a Run may not start, as an API error.
type Refusal struct {
	Status  int
	Type    string
	Message string
}

func (r *Refusal) Error() string { return r.Message }

// Allow says whether a Run may start: whether this Machine is linked to an
// Account that SubsRelay still accepts. Every Plan runs locally without limit,
// so nothing is counted. A build that trusts no machine service key allows
// every Run.
func (a *Account) Allow() error {
	if !a.Enforced() {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.load(); a.st == nil {
		msg := "This machine isn't linked to a SubsRelay account. Run `agid link` on it (Free is fine), then try again."
		if err != nil {
			msg = "SubsRelay's link to your account on this machine is damaged. Run `agid link` on it, then try again."
		}
		return &Refusal{http.StatusForbidden, "account_required", msg}
	}
	if r := a.check(); r != nil {
		a.kickLocked() // a Check-in now might lift it
		return r
	}
	return nil
}

// check says why Runs are refused on a linked Machine, or nil. It needs a.st.
func (a *Account) check() *Refusal {
	if a.st.Refusal != "" {
		return &Refusal{http.StatusForbidden, "permission_denied", a.st.Refusal}
	}
	if a.plan == nil {
		return &Refusal{http.StatusForbidden, "permission_denied",
			"This machine has no valid plan from SubsRelay yet. Check that it can reach the internet; `agid doctor` shows what is wrong."}
	}
	return nil
}

// kickLocked asks Run to check in now, at most once every kickGap.
func (a *Account) kickLocked() {
	now := a.now()
	if now.Sub(a.kicked) < kickGap {
		return
	}
	a.kicked = now
	a.next = time.Time{}
	select {
	case a.kick <- struct{}{}:
	default:
	}
}
