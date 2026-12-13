package account

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/checkin"
)

// Refusal is why a Run may not start, as an API error.
type Refusal struct {
	Status  int
	Type    string
	Message string
}

func (r *Refusal) Error() string { return r.Message }

// Notice is what a Run's response tells the client about the Plan.
type Notice struct {
	RunsLeft int64  // Free Runs left this month after this one; -1 on other Plans or when nothing is enforced
	Warning  string // say this to the Owner, or ""
}

// Start counts one Run, or says why it may not start. undo gives the Run
// back, for when a later check refuses it.
func (a *Account) Start() (Notice, func(), error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	loadErr := a.load()
	if a.st == nil {
		if !a.Enforced() {
			return Notice{RunsLeft: -1}, func() {}, nil
		}
		msg := "This machine isn't linked to a SubsRelay account. Run `agid link` on it (Free is fine), then try again."
		if loadErr != nil {
			msg = "SubsRelay's link to your account on this machine is damaged. Run `agid link` on it, then try again."
		}
		return Notice{}, nil, &Refusal{http.StatusForbidden, "account_required", msg}
	}
	now := a.clock()
	notice, refusal, retry := a.check(now, 1)
	if refusal != nil && a.Enforced() {
		if retry {
			a.kickLocked()
		}
		return Notice{}, nil, refusal
	}
	if !a.Enforced() {
		notice = Notice{RunsLeft: -1}
	}
	a.st.Runs++
	a.st.Seen = now
	month := a.st.Month
	if err := a.save(); err != nil {
		return Notice{}, nil, &Refusal{http.StatusInternalServerError, "server_error", "could not count the run: " + err.Error()}
	}
	var once sync.Once
	undo := func() {
		once.Do(func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if a.load() == nil && a.st != nil && a.st.Month == month && a.st.Runs > 0 {
				a.st.Runs--
				a.save()
			}
		})
	}
	return notice, undo, nil
}

// check says what the Plan allows now, for a Run about to start (starting 1)
// or for the status (starting 0). retry is whether a Check-in now might lift
// the refusal. It needs a.st.
func (a *Account) check(now time.Time, starting int64) (notice Notice, refusal *Refusal, retry bool) {
	notice = Notice{RunsLeft: -1}
	if a.st.Refusal != "" {
		return notice, &Refusal{http.StatusForbidden, "permission_denied", a.st.Refusal}, true
	}
	p := a.plan
	if p == nil {
		return notice, &Refusal{http.StatusForbidden, "permission_denied",
			"This machine has no valid plan from SubsRelay yet. Check that it can reach the internet; `agid doctor` shows what is wrong."}, true
	}
	if p.Unlimited() {
		if !now.Before(p.Expires) {
			return notice, &Refusal{http.StatusForbidden, "permission_denied", fmt.Sprintf(
				"SubsRelay last checked in with your account on %s, over 30 days ago, so runs are paused. "+
					"Connect this machine to the internet and keep `agid serve` running; runs resume at the next check-in.",
				day(p.Issued))}, true
		}
		if now.After(p.Expires.Add(-warnExpiry)) {
			notice.Warning = fmt.Sprintf("SubsRelay last checked in with your account on %s. Runs pause on %s unless it checks in before then.",
				day(p.Issued), day(p.Expires))
		}
		return notice, nil, false
	}
	used := a.used()
	left := p.Allowance - used
	if left < 1 {
		msg := fmt.Sprintf("This machine has used all %d runs of the Free plan for %s. They reset at its first check-in "+
			"next month, or choose Unlimited Local at %s/billing.", p.Allowance, monthName(a.st.Month), portalURL)
		// Only a Check-in in a new month resets the allowance.
		return notice, &Refusal{http.StatusTooManyRequests, "insufficient_quota", msg}, checkin.MonthOf(now) > a.st.Month
	}
	notice.RunsLeft = left - starting
	if float64(used+starting) >= warnShare*float64(p.Allowance) {
		notice.Warning = fmt.Sprintf("%d of %d Free runs left this month on this machine. Unlimited Local has no limit: %s/billing.",
			notice.RunsLeft, p.Allowance, portalURL)
	}
	return notice, nil, false
}

// used is the Runs this Machine has started in the statement's month: its
// own count, or what it last reported if that is more, since a signed
// statement cannot be edited and the file can.
func (a *Account) used() int64 {
	n := a.st.Runs
	if a.plan != nil && a.plan.Month == a.st.Month && a.plan.Used > n {
		n = a.plan.Used
	}
	return n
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

func day(t time.Time) string { return t.Local().Format("2 January 2006") }

func monthName(m string) string {
	t, err := time.Parse("2006-01", m)
	if err != nil {
		return m
	}
	return t.Format("January 2006")
}
