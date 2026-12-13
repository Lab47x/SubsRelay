package account

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lab47x/agenticid/internal/checkin"
)

// ServiceError is an answer from the machine service other than success.
type ServiceError struct {
	Status  int
	Message string
}

func (e *ServiceError) Error() string { return e.Message }

// CheckService checks a machine service address: https, or http to this
// computer for testing. The Machine's token is sent there.
func CheckService(raw string) (string, error) {
	u, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%q is not a machine service address", raw)
	}
	host := u.Hostname()
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", fmt.Errorf("the machine service address %q must start with https://", raw)
	}
	return u.String(), nil
}

// call posts body as JSON and decodes a successful answer into out. An answer
// other than 2xx is a *ServiceError; a network failure is any other error.
func (a *Account) call(ctx context.Context, service, path, token string, body, out any) (int, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", service+path, bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "agid/"+a.version)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := a.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("could not reach SubsRelay at %s: %w", service, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBodyBytes))
	if err != nil {
		return res.StatusCode, fmt.Errorf("reading SubsRelay's answer: %w", err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		var e checkin.Error
		if json.Unmarshal(raw, &e) != nil || e.Error == "" {
			e.Error = fmt.Sprintf("SubsRelay answered %s", res.Status)
		}
		return res.StatusCode, &ServiceError{res.StatusCode, e.Error}
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return res.StatusCode, fmt.Errorf("SubsRelay's answer is not what agid expects; update agid: %w", err)
		}
	}
	return res.StatusCode, nil
}

// Link links this Machine to an Account. It asks the machine service for a
// link, has show give the Owner its code and address, and waits until they
// approve it in the portal, the link expires, or ctx ends.
func (a *Account) Link(ctx context.Context, service, name string, show func(checkin.Link)) (Status, error) {
	service, err := CheckService(service)
	if err != nil {
		return Status{}, err
	}
	a.mu.Lock()
	_ = a.load()
	linked := a.st != nil
	a.mu.Unlock()
	if linked {
		return Status{}, ErrLinked
	}
	// A damaged file (err) is replaced by the new link.
	var l checkin.Link
	if _, err := a.call(ctx, service, "/v1/link", "", checkin.LinkRequest{Name: name, Platform: Platform()}, &l); err != nil {
		return Status{}, err
	}
	if u, err := url.Parse(l.URL); err != nil || (u.Scheme != "https" && u.Scheme != "http") || l.ID == "" || l.Poll == "" {
		return Status{}, errors.New("SubsRelay's link answer is not what agid expects; update agid")
	}
	show(l)
	wait := time.Duration(l.Interval) * time.Second
	if wait < time.Second || wait > 30*time.Second {
		wait = 3 * time.Second
	}
	if a.pollEvery > 0 {
		wait = a.pollEvery
	}
	// The service says when the link has expired (410). This deadline only stops agid waiting
	// forever on a service that never answers; it counts from this computer's own clock, because a
	// wrong clock must not end a link early.
	deadline := a.now().Add(linkWait)
	for {
		select {
		case <-ctx.Done():
			return Status{}, ctx.Err()
		case <-time.After(wait):
		}
		var res checkin.PollResult
		code, err := a.call(ctx, service, "/v1/link/poll", "", checkin.PollRequest{ID: l.ID, Poll: l.Poll}, &res)
		var se *ServiceError
		switch {
		case errors.As(err, &se):
			return Status{}, err
		case err != nil:
			// A network failure while waiting: keep asking until the link expires.
			if a.now().After(deadline) {
				return Status{}, err
			}
			continue
		case code == http.StatusAccepted || res.Status == checkin.Pending:
			if a.now().After(deadline) {
				return Status{}, errors.New("the link expired before it was approved; run `agid link` again")
			}
			continue
		}
		if res.Status != checkin.Linked || res.Token == "" || res.Machine == "" || res.Plan == nil {
			return Status{}, errors.New("SubsRelay's link answer is not what agid expects; update agid")
		}
		return a.saveLink(service, name, res)
	}
}

func (a *Account) saveLink(service, name string, res checkin.PollResult) (Status, error) {
	st, err := a.verify(*res.Plan)
	if err != nil {
		return Status{}, fmt.Errorf("the plan SubsRelay sent is not valid: %w", err)
	}
	if st.Machine != res.Machine {
		return Status{}, errors.New("the plan SubsRelay sent is for another machine")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	a.st = &state{Service: service, Machine: res.Machine, Name: name, Token: res.Token, Plan: res.Plan,
		Month: st.Month, Runs: st.Used, Seen: st.Issued, LinkedAt: now, CheckedIn: now}
	a.decodePlan()
	if err := a.save(); err != nil {
		return Status{}, err
	}
	return a.statusLocked(), nil
}

// Checkin reports this Machine's Runs and collects its Plan. A Machine
// removed in the portal is unlinked here too (ErrNotLinked).
func (a *Account) Checkin(ctx context.Context) error {
	a.mu.Lock()
	if err := a.load(); err != nil {
		a.mu.Unlock()
		return err
	}
	if a.st == nil {
		a.mu.Unlock()
		return ErrNotLinked
	}
	sent := *a.st
	a.mu.Unlock()

	var signed checkin.Signed
	_, err := a.call(ctx, sent.Service, "/v1/checkin", sent.Token,
		checkin.CheckinRequest{Month: sent.Month, Runs: sent.Runs, Version: a.version, Platform: Platform()}, &signed)

	a.mu.Lock()
	defer a.mu.Unlock()
	if lerr := a.load(); lerr != nil {
		return lerr
	}
	if a.st == nil || a.st.Token != sent.Token {
		return ErrNotLinked // unlinked or linked anew meanwhile
	}
	var se *ServiceError
	switch {
	case errors.As(err, &se) && se.Status == http.StatusUnauthorized:
		// Removed in the portal, or its Account deleted.
		if ferr := a.forget(); ferr != nil {
			return ferr
		}
		return fmt.Errorf("%w (%s)", ErrNotLinked, se.Message)
	case errors.As(err, &se) && (se.Status == http.StatusPaymentRequired || se.Status == http.StatusForbidden):
		a.st.Refusal, a.st.Plan, a.plan = se.Message, nil, nil
		a.st.CheckedIn, a.st.CheckinError = a.now(), ""
		if serr := a.save(); serr != nil {
			return serr
		}
		return err
	case err != nil:
		a.st.CheckinError = err.Error()
		a.save()
		return err
	}
	st, err := a.verify(signed)
	if err == nil && st.Machine != a.st.Machine {
		err = errors.New("the plan is for another machine")
	}
	if err != nil {
		a.st.CheckinError = "the plan SubsRelay sent is not valid: " + err.Error()
		a.save()
		return errors.New(a.st.CheckinError)
	}
	switch {
	case st.Month > a.st.Month:
		// A new month: Runs started since the report count in it.
		runs := int64(0)
		if a.st.Month == sent.Month && a.st.Runs > sent.Runs {
			runs = a.st.Runs - sent.Runs
		}
		a.st.Month, a.st.Runs = st.Month, max(runs, st.Used)
	case st.Month == a.st.Month:
		a.st.Runs = max(a.st.Runs, st.Used)
	}
	a.st.Plan, a.st.Refusal, a.st.CheckinError = &signed, "", ""
	a.st.CheckedIn = a.now()
	// The service's clock is the one to trust: a time this computer once saw, when its clock was
	// ahead, must not outlive a fresh statement.
	a.st.Seen = st.Issued
	a.decodePlan()
	return a.save()
}

// Unlink removes this Machine from its Account and forgets the link. It
// reports its Runs first. told is false when the machine service could not be
// reached: the Machine is unlinked here, and the Owner should remove it in the
// portal.
func (a *Account) Unlink(ctx context.Context) (told bool, err error) {
	a.mu.Lock()
	err = a.load()
	linked := a.st != nil
	a.mu.Unlock()
	if !linked {
		if err != nil {
			return false, err
		}
		return false, ErrNotLinked
	}
	if err := a.Checkin(ctx); errors.Is(err, ErrNotLinked) {
		return true, nil // removed in the portal already
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.load(); err != nil || a.st == nil {
		return true, err
	}
	_, err = a.call(ctx, a.st.Service, "/v1/unlink", a.st.Token, struct{}{}, nil)
	var se *ServiceError
	told = err == nil || (errors.As(err, &se) && se.Status == http.StatusUnauthorized)
	return told, a.forget()
}

// Run checks in while ctx lasts: at once, then when each statement says,
// sooner when a refused Run might be lifted, and with growing pauses after a
// failure.
func (a *Account) Run(ctx context.Context, log *slog.Logger, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if a.due() {
			err := a.Checkin(ctx)
			a.schedule(err)
			switch {
			case err == nil:
			case errors.Is(err, ErrNotLinked):
				log.Warn("this machine is no longer linked to a SubsRelay account", "err", err)
			case ctx.Err() != nil:
				return
			default:
				log.Warn("SubsRelay check-in failed", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-a.kick:
		}
	}
}

func (a *Account) due() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.load() != nil || a.st == nil {
		return false
	}
	if a.st.Token != a.nextFor {
		return true // linked since the last Check-in: check in now
	}
	return !a.now().Before(a.next)
}

func (a *Account) schedule(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.st == nil {
		a.nextFor = ""
		return
	}
	a.nextFor = a.st.Token
	var se *ServiceError
	if err == nil || errors.As(err, &se) && (se.Status == http.StatusPaymentRequired || se.Status == http.StatusForbidden) {
		a.failures = 0
		every := defaultCheckinEvery
		if a.plan != nil && a.plan.CheckinIn > 0 {
			every = time.Duration(a.plan.CheckinIn) * time.Second
		}
		a.next = a.now().Add(every)
		return
	}
	wait := retryFirst << min(a.failures, 4)
	a.failures++
	a.next = a.now().Add(min(wait, retryMost))
}
