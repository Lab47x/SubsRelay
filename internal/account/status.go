package account

import "time"

// Status is the link and Plan as `agid doctor` and the dashboard show them.
type Status struct {
	Enforced     bool      `json:"enforced"` // whether this build holds Runs to a Plan
	Linked       bool      `json:"linked"`
	Service      string    `json:"service,omitempty"`
	Machine      string    `json:"machine,omitempty"`
	Name         string    `json:"name,omitempty"`
	Account      string    `json:"account,omitempty"` // the Account's username
	Plan         string    `json:"plan,omitempty"`    // free, local, cloud or business
	Month        string    `json:"month,omitempty"`
	Allowance    int64     `json:"allowance,omitempty"` // Free only
	Used         int64     `json:"used"`
	RunsLeft     int64     `json:"runs_left"` // Free only; -1 otherwise
	Expires      time.Time `json:"expires,omitzero"`
	CheckedIn    time.Time `json:"checked_in,omitzero"`
	CheckinError string    `json:"checkin_error,omitempty"` // the last Check-in's failure, if it failed
	Problem      string    `json:"problem,omitempty"`       // why Runs are refused now, when enforced
	Warning      string    `json:"warning,omitempty"`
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
	s := Status{Enforced: a.Enforced(), RunsLeft: -1}
	if a.st == nil {
		if s.Enforced {
			s.Problem = "This machine isn't linked to a SubsRelay account, so requests are refused. Run `agid link`."
		}
		return s
	}
	s.Linked, s.Service, s.Machine, s.Name = true, a.st.Service, a.st.Machine, a.st.Name
	s.Month, s.CheckedIn, s.CheckinError = a.st.Month, a.st.CheckedIn, a.st.CheckinError
	if p := a.plan; p != nil {
		s.Account, s.Plan, s.Expires = p.Account, p.Plan, p.Expires
		if !p.Unlimited() {
			s.Allowance = p.Allowance
		}
	}
	s.Used = a.st.Runs
	if a.plan != nil {
		s.Used = a.used()
	}
	notice, refusal, _ := a.check(a.clock(), 0)
	if s.Enforced {
		s.Warning = notice.Warning
		if refusal != nil {
			s.Problem = refusal.Message
		}
	}
	if a.plan != nil && !a.plan.Unlimited() {
		s.RunsLeft = max(0, a.plan.Allowance-s.Used)
	}
	return s
}
