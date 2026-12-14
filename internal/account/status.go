package account

import "time"

// Status is the link and Plan as `agid doctor` and the dashboard show them.
type Status struct {
	Enforced     bool      `json:"enforced"` // whether this build requires a linked Account
	Linked       bool      `json:"linked"`
	Service      string    `json:"service,omitempty"`
	Machine      string    `json:"machine,omitempty"`
	Name         string    `json:"name,omitempty"`
	Account      string    `json:"account,omitempty"` // the Account's username
	Plan         string    `json:"plan,omitempty"`    // free, cloud or business
	CheckedIn    time.Time `json:"checked_in,omitzero"`
	CheckinError string    `json:"checkin_error,omitempty"` // the last Check-in's failure, if it failed
	Problem      string    `json:"problem,omitempty"`       // why Runs are refused now, when enforced
}

// Status reads the link and Plan.
func (a *Account) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	err := a.load()
	s := a.statusLocked()
	if err != nil && a.Enforced() {
		s.Problem = err.Error()
	}
	return s
}

func (a *Account) statusLocked() Status {
	s := Status{Enforced: a.Enforced()}
	if a.st == nil {
		if s.Enforced {
			s.Problem = "This machine isn't linked to a SubsRelay account, so requests are refused. Run `agid link`."
		}
		return s
	}
	s.Linked, s.Service, s.Machine, s.Name = true, a.st.Service, a.st.Machine, a.st.Name
	s.CheckedIn, s.CheckinError = a.st.CheckedIn, a.st.CheckinError
	if p := a.plan; p != nil {
		s.Account, s.Plan = p.Account, p.Plan
	}
	if r := a.check(); r != nil && s.Enforced {
		s.Problem = r.Message
	}
	return s
}
