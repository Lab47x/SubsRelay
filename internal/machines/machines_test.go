package machines

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lab47x/agenticid/db"
	"github.com/lab47x/agenticid/internal/account"
	"github.com/lab47x/agenticid/internal/checkin"
)

// These tests need Postgres. Set MACHINES_TEST_DATABASE_URL to a superuser connection; each run
// creates and drops its own database, and runs the service as a role with only the grants
// db/README.md lists.
func testDB(t *testing.T) (admin *pgx.Conn, service *pgxpool.Pool) {
	t.Helper()
	base := os.Getenv("MACHINES_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("set MACHINES_TEST_DATABASE_URL to run the machine service tests against Postgres")
	}
	ctx := context.Background()
	root, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 6)
	rand.Read(b)
	name := "machines_test_" + hex.EncodeToString(b)
	if _, err := root.Exec(ctx, "create database "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		root.Exec(context.Background(), "drop database "+name+" with (force)")
		root.Close(context.Background())
	})
	cfg, _ := pgx.ParseConfig(base)
	cfg.Database = name
	admin, err = pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close(context.Background()) })
	if err := db.Apply(ctx, execer{admin}, db.Order...); err != nil {
		t.Fatal(err)
	}
	// The grants db/README.md gives the machine service's role, and nothing more.
	role := name + "_svc"
	for _, stmt := range []string{
		"create role " + role + " login password 'test'",
		"grant usage on schema public, relay, machine to " + role,
		"grant select on account_entitlements, ready_commands, revoked_access to " + role,
		"grant select, insert, update, delete on relay.machines, relay.monthly_usage, relay.link_tickets, relay.receipts to " + role,
		"grant select, insert, update, delete on machine.link_secrets, machine.tokens, machine.usage to " + role,
	} {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			t.Fatal(stmt, err)
		}
	}
	t.Cleanup(func() {
		root.Exec(context.Background(), "drop database if exists "+name+" with (force)")
		root.Exec(context.Background(), "drop role if exists "+role)
	})
	pcfg, _ := pgxpool.ParseConfig(base)
	pcfg.ConnConfig.Database, pcfg.ConnConfig.User, pcfg.ConnConfig.Password = name, role, "test"
	service, err = pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(service.Close)
	return admin, service
}

type execer struct{ c *pgx.Conn }

func (e execer) Exec(ctx context.Context, sql string) error {
	_, err := e.c.Exec(ctx, sql)
	return err
}

type env struct {
	t     *testing.T
	admin *pgx.Conn
	svc   *Service
	pub   ed25519.PublicKey
	ts    *httptest.Server
	clock time.Time
}

func newEnv(t *testing.T) *env {
	admin, pool := testDB(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	e := &env{t: t, admin: admin, pub: pub, clock: time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)}
	e.svc = New(pool, priv, "https://portal.example", 500)
	e.svc.now = func() time.Time { return e.clock }
	e.ts = httptest.NewServer(e.svc.Handler())
	t.Cleanup(e.ts.Close)
	// Portal side: three Accounts on different Plans.
	e.sql(`insert into "user"(id, name, email) values ('alice','Alice','a@example.com'),
		('bob','Bob','b@example.com'), ('carol','Carol','c@example.com');
		insert into profiles(user_id, handle, plan) values ('alice','alice-1111','free'),
		('bob','bob-2222','local'), ('carol','carol-3333','cloud')`)
	return e
}

func (e *env) sql(query string, args ...any) {
	e.t.Helper()
	if _, err := e.admin.Exec(context.Background(), query, args...); err != nil {
		e.t.Fatal(query, err)
	}
}

func (e *env) post(path, token string, body any, out any) int {
	e.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", e.ts.URL+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil {
		json.NewDecoder(res.Body).Decode(out)
	}
	return res.StatusCode
}

func (e *env) apply() int {
	e.t.Helper()
	n, err := e.svc.ApplyCommands(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

// link starts a link, approves it in the portal as user and applies it, returning the poll's answer.
func (e *env) link(user, name string) (int, checkin.PollResult, checkin.Error) {
	e.t.Helper()
	var l checkin.Link
	if code := e.post("/v1/link", "", checkin.LinkRequest{Name: name, Platform: "linux/amd64"}, &l); code != 201 {
		e.t.Fatalf("link: %d", code)
	}
	e.approve(user, l)
	e.apply()
	return e.poll(l)
}

// approve does what the portal's /device/approve does with the ticket in the link's URL.
func (e *env) approve(user string, l checkin.Link) {
	e.t.Helper()
	u, _ := url.Parse(l.URL)
	var id string
	err := e.admin.QueryRow(context.Background(), `select id::text from relay.link_tickets
		where ticket_hash=$1 and display_code=$2`, digest(u.Query().Get("ticket")), l.Code).Scan(&id)
	if err != nil || id != l.ID {
		e.t.Fatalf("portal could not find the ticket from the URL: %v %s", err, id)
	}
	e.sql(`insert into commands(user_id, kind, ticket) values ($1, 'approve', $2)`, user, id)
}

func (e *env) poll(l checkin.Link) (int, checkin.PollResult, checkin.Error) {
	e.t.Helper()
	var raw json.RawMessage
	code := e.post("/v1/link/poll", "", checkin.PollRequest{ID: l.ID, Poll: l.Poll}, &raw)
	var res checkin.PollResult
	var fail checkin.Error
	json.Unmarshal(raw, &res)
	json.Unmarshal(raw, &fail)
	return code, res, fail
}

func (e *env) checkin(token string, runs int64) (int, checkin.Statement, string) {
	e.t.Helper()
	var raw json.RawMessage
	code := e.post("/v1/checkin", token, checkin.CheckinRequest{Month: checkin.MonthOf(e.clock), Runs: runs,
		Version: "1.0.0", Platform: "linux/amd64"}, &raw)
	if code != 200 {
		var fail checkin.Error
		json.Unmarshal(raw, &fail)
		return code, checkin.Statement{}, fail.Error
	}
	var signed checkin.Signed
	json.Unmarshal(raw, &signed)
	st, err := signed.Verify(e.pub)
	if err != nil {
		e.t.Fatal(err)
	}
	return code, st, ""
}

func (e *env) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.admin.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		e.t.Fatal(query, err)
	}
	return n
}

func TestLinkCheckinAndRemove(t *testing.T) {
	e := newEnv(t)
	var l checkin.Link
	if code := e.post("/v1/link", "", checkin.LinkRequest{Name: "Studio", Platform: "darwin/arm64"}, &l); code != 201 {
		t.Fatalf("link: %d", code)
	}
	if !strings.HasPrefix(l.URL, "https://portal.example/device?ticket=") || len(l.Code) != 9 || l.Code[4] != '-' {
		t.Fatalf("link: %+v", l)
	}
	if strings.Contains(l.URL, l.Poll) {
		t.Fatal("the poll secret is in the browser URL")
	}
	// Before approval the poll waits; a wrong poll secret looks like an unknown link.
	if code, res, _ := e.poll(l); code != 202 || res.Status != checkin.Pending {
		t.Fatalf("poll before approval: %d %+v", code, res)
	}
	if code := e.post("/v1/link/poll", "", checkin.PollRequest{ID: l.ID, Poll: l.Poll + "x"}, nil); code != 404 {
		t.Fatalf("wrong poll secret: %d", code)
	}

	e.approve("alice", l)
	if n := e.apply(); n != 1 {
		t.Fatalf("applied %d", n)
	}
	if n := e.apply(); n != 0 {
		t.Fatalf("applied the approval twice: %d", n)
	}
	code, res, _ := e.poll(l)
	if code != 200 || res.Status != checkin.Linked || !strings.HasPrefix(res.Token, "agid_mt_") || res.Plan == nil {
		t.Fatalf("poll after approval: %d %+v", code, res)
	}
	st, err := res.Plan.Verify(e.pub)
	if err != nil || st.Plan != "free" || st.Allowance != 500 || st.Account != "alice-1111" ||
		st.Machine != res.Machine || st.Month != "2026-12" || !st.Expires.IsZero() {
		t.Fatalf("plan at link: %+v %v", st, err)
	}
	// The token comes once.
	if code, _, _ := e.poll(l); code != 410 {
		t.Fatalf("second poll: %d", code)
	}
	if e.count(`select count(*) from relay.receipts where successful and machine_id=$1`, res.Machine) != 1 {
		t.Fatal("no receipt naming the machine")
	}
	token := res.Token

	// Check-ins record runs; a lower or repeated count never lowers the month's total.
	if code, st, msg := e.checkin(token, 42); code != 200 || st.Allowance != 500 || st.Used != 42 {
		t.Fatalf("checkin: %d %+v %s", code, st, msg)
	}
	e.checkin(token, 10)
	if n := e.count(`select runs from relay.monthly_usage where user_id='alice' and month_start='2026-12-01'`); n != 42 {
		t.Fatalf("monthly runs %d", n)
	}
	if e.count(`select count(*) from relay.machines where user_id='alice' and online and platform='linux/amd64'`) != 1 {
		t.Fatal("machine not online after check-in")
	}
	if code := e.post("/v1/checkin", token, checkin.CheckinRequest{Month: "2027-01", Runs: 1}, nil); code != 400 {
		t.Fatalf("future month: %d", code)
	}

	// Free has room for one machine: a second link is refused when applied.
	code, _, fail := e.link("alice", "Laptop")
	if code != 410 || !strings.Contains(fail.Error, "Free includes one machine") {
		t.Fatalf("second free machine: %d %s", code, fail.Error)
	}
	if e.count(`select count(*) from relay.receipts where not successful`) != 1 {
		t.Fatal("refused link has no failed receipt")
	}

	// Removal in the portal takes effect at once, before it is applied.
	e.sql(`insert into commands(user_id, kind, machine_id) values ('alice', 'remove', $1)`, res.Machine)
	if code, _, _ := e.checkin(token, 50); code != 401 {
		t.Fatalf("check-in after removal was recorded: %d", code)
	}
	e.apply()
	if e.count(`select count(*) from relay.machines where user_id='alice'`) != 0 ||
		e.count(`select count(*) from machine.tokens where user_id='alice'`) != 0 {
		t.Fatal("machine or token left after removal")
	}
	if code, _, _ := e.checkin(token, 50); code != 401 {
		t.Fatalf("check-in after removal was applied: %d", code)
	}
}

func TestUnlimitedPlansDowngradesAndLocks(t *testing.T) {
	e := newEnv(t)
	_, first, _ := e.link("bob", "Desk")
	e.clock = e.clock.Add(time.Minute)
	_, second, _ := e.link("bob", "Laptop")
	if first.Token == "" || second.Token == "" {
		t.Fatal("Unlimited Local should link two machines")
	}
	code, st, _ := e.checkin(second.Token, 7)
	if code != 200 || st.Plan != "local" || st.Allowance != 0 || !st.Expires.Equal(e.clock.Add(StatementTTL)) {
		t.Fatalf("unlimited statement: %d %+v", code, st)
	}
	// Two machines' runs add up for the account.
	e.checkin(first.Token, 5)
	if n := e.count(`select runs from relay.monthly_usage where user_id='bob'`); n != 12 {
		t.Fatalf("monthly runs %d", n)
	}

	// After a downgrade to Free only the machine linked first keeps working.
	e.sql(`update profiles set plan='free' where user_id='bob'`)
	if code, _, msg := e.checkin(second.Token, 8); code != 402 || !strings.Contains(msg, "Free includes one machine") {
		t.Fatalf("second machine on free: %d %s", code, msg)
	}
	// Free's allowance is for the Account's month, so the other machine's 7 runs count against it.
	if code, st, _ := e.checkin(first.Token, 6); code != 200 || st.Allowance != 493 || st.Used != 6 {
		t.Fatalf("first machine on free: %d %+v", code, st)
	}

	// A locked account gets no statement.
	e.sql(`update profiles set locked_at=now() where user_id='bob'`)
	if code, _, _ := e.checkin(first.Token, 6); code != 403 {
		t.Fatalf("locked account: %d", code)
	}

	// The portal's revoke_all removes every machine, even on a locked account.
	e.sql(`insert into commands(user_id, kind) values ('bob', 'revoke_all')`)
	e.apply()
	if e.count(`select count(*) from relay.machines where user_id='bob'`) != 0 {
		t.Fatal("revoke_all left machines")
	}
}

func TestUnlinkFromAgid(t *testing.T) {
	e := newEnv(t)
	_, res, _ := e.link("bob", "Desk")
	if code := e.post("/v1/unlink", res.Token, struct{}{}, nil); code != 204 {
		t.Fatalf("unlink: %d", code)
	}
	if e.count(`select count(*) from relay.machines where user_id='bob'`) != 0 {
		t.Fatal("machine left after unlink")
	}
	if code := e.post("/v1/unlink", res.Token, struct{}{}, nil); code != 401 {
		t.Fatalf("second unlink: %d", code)
	}
}

func TestExpiredLinksCloudCommandsAndTidying(t *testing.T) {
	e := newEnv(t)
	var l checkin.Link
	e.post("/v1/link", "", checkin.LinkRequest{Name: "Desk", Platform: "linux/amd64"}, &l)
	e.approve("bob", l)
	e.clock = e.clock.Add(LinkTTL + time.Second)
	e.apply()
	if code, _, fail := e.poll(l); code != 410 || !strings.Contains(fail.Error, "expired") {
		t.Fatalf("expired link: %d %s", code, fail.Error)
	}

	// Cloud has not launched: an assign fails and changes nothing.
	machine := "6f1c4c5e-9d2b-4c55-8a49-2b8f43c4a001"
	e.sql(`insert into relay.machines(id, user_id, name, platform, online, last_seen, linked_at)
		values ($1, 'carol', 'Box', 'linux', true, $2, $2)`, machine, e.clock.Add(-10*time.Hour))
	e.sql(`insert into commands(user_id, kind, machine_id) values ('carol', 'assign', $1)`, machine)
	e.apply()
	if e.count(`select count(*) from relay.receipts r join commands c on c.id=r.command_id
		where c.kind='assign' and not r.successful`) != 1 ||
		e.count(`select count(*) from relay.machines where cloud_label is not null`) != 0 {
		t.Fatal("assign was not refused")
	}

	// A machine that stopped checking in shows as offline; old tickets go.
	if err := e.svc.Tidy(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.count(`select count(*) from relay.machines where id=$1 and not online`, machine) != 1 {
		t.Fatal("stale machine still online")
	}
	e.clock = e.clock.Add(25 * time.Hour)
	e.svc.Tidy(context.Background())
	if e.count(`select count(*) from relay.link_tickets`) != 0 || e.count(`select count(*) from machine.link_secrets`) != 0 {
		t.Fatal("expired tickets kept")
	}
}

func TestLinkRequestsAreChecked(t *testing.T) {
	e := newEnv(t)
	e.svc.limiter = newLimiter(2, time.Minute)
	for i, want := range []int{400, 400, 429} {
		body := checkin.LinkRequest{Name: "", Platform: "linux"}
		if i == 1 {
			body.Name = "bad\nname"
		}
		if code := e.post("/v1/link", "", body, nil); code != want {
			t.Fatalf("request %d: %d, want %d", i, code, want)
		}
	}
	if code := e.post("/v1/link/poll", "", map[string]string{"id": "x", "poll": "y", "extra": "z"}, nil); code != 400 {
		t.Fatalf("unknown field: %d", code)
	}
	if code := e.post("/v1/checkin", "agid_sk_notamachine", checkin.CheckinRequest{Month: "2026-12"}, nil); code != 401 {
		t.Fatalf("api key as machine token: %d", code)
	}
}

func TestDisplayCodes(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		c := displayCode()
		if len(c) != 9 || c[4] != '-' || strings.ContainsAny(c, "01IOL") {
			t.Fatalf("code %q", c)
		}
		seen[c] = true
	}
	if len(seen) < 199 {
		t.Fatalf("codes repeat: %d distinct of 200", len(seen))
	}
}

func TestFreeAllowanceSurvivesRelinking(t *testing.T) {
	e := newEnv(t)
	_, first, _ := e.link("alice", "Desk")
	e.checkin(first.Token, 120)
	e.sql(`insert into commands(user_id, kind, machine_id) values ('alice', 'remove', $1)`, first.Machine)
	e.apply()

	// The new machine starts with what is left of the Account's month, not a fresh allowance.
	code, second, _ := e.link("alice", "Desk again")
	if code != 200 {
		t.Fatalf("link after removal: %d", code)
	}
	st, err := second.Plan.Verify(e.pub)
	if err != nil || st.Allowance != 380 || st.Used != 0 {
		t.Fatalf("plan after relinking: %+v %v", st, err)
	}
	if _, st, _ := e.checkin(second.Token, 3); st.Allowance != 380 || st.Used != 3 {
		t.Fatalf("check-in after relinking: %+v", st)
	}

	// A machine that was offline across the turn of the month reports last month's runs and gets this month's statement.
	var raw checkin.Signed
	if code := e.post("/v1/checkin", second.Token, checkin.CheckinRequest{Month: "2026-11", Runs: 9}, &raw); code != 200 {
		t.Fatalf("last month's report: %d", code)
	}
	if st, _ := raw.Verify(e.pub); st.Month != "2026-12" || st.Used != 3 {
		t.Fatalf("statement after last month's report: %+v", st)
	}
	if n := e.count(`select runs from relay.monthly_usage where user_id='alice' and month_start='2026-11-01'`); n != 9 {
		t.Fatalf("last month's runs %d", n)
	}
	// One offline for over a year is still answered; its count is dropped.
	if code := e.post("/v1/checkin", second.Token, checkin.CheckinRequest{Month: "2025-10", Runs: 9}, nil); code != 200 {
		t.Fatalf("report from over a year ago: %d", code)
	}
	if n := e.count(`select count(*) from machine.usage where month_start < '2025-12-01'`); n != 0 {
		t.Fatalf("kept %d counts from over a year ago", n)
	}
}

// TestAgidAgainstTheService runs agid's own account client against the service: link through the
// portal, count runs, check in, and get unlinked by a removal in the portal.
func TestAgidAgainstTheService(t *testing.T) {
	e := newEnv(t)
	t.Setenv("AGID_ACCOUNT_KEYS", base64.StdEncoding.EncodeToString(e.pub))
	dir := t.TempDir()
	acct, err := account.Open(dir, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, err := acct.Link(ctx, e.ts.URL, "Studio", func(l checkin.Link) {
		e.approve("alice", l)
		e.apply()
	})
	if err != nil || s.Plan != checkin.Free || s.Account != "alice-1111" || s.RunsLeft != 500 {
		t.Fatalf("link: %+v %v", s, err)
	}
	for i := 0; i < 3; i++ {
		if _, _, err := acct.Start(); err != nil {
			t.Fatal(err)
		}
	}
	if err := acct.Checkin(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`select runs from relay.monthly_usage where user_id='alice'`); n != 3 {
		t.Fatalf("monthly runs %d", n)
	}
	if e.count(`select count(*) from relay.machines where user_id='alice' and name='Studio'`) != 1 {
		t.Fatal("machine not listed under its name")
	}
	e.sql(`insert into commands(user_id, kind, machine_id) values ('alice', 'remove', $1)`, s.Machine)
	if err := acct.Checkin(ctx); !errors.Is(err, account.ErrNotLinked) {
		t.Fatalf("check-in after removal: %v", err)
	}
	if _, _, err := acct.Start(); err == nil {
		t.Fatal("a removed machine still runs")
	}
}

func TestPollAppliesTheApprovalWithoutASweep(t *testing.T) {
	e := newEnv(t)
	_, old, _ := e.link("alice", "Old")
	// On Free, alice removes her machine in the portal and approves a new one. No sweep runs.
	var l checkin.Link
	e.post("/v1/link", "", checkin.LinkRequest{Name: "New", Platform: "linux/amd64"}, &l)
	e.sql(`insert into commands(user_id, kind, machine_id) values ('alice', 'remove', $1)`, old.Machine)
	e.approve("alice", l)
	// agid's next poll applies the removal and then the link, oldest first, so Free has room.
	code, res, fail := e.poll(l)
	if code != 200 || res.Status != checkin.Linked || res.Token == "" {
		t.Fatalf("poll after approval: %d %+v %s", code, res, fail.Error)
	}
	if e.count(`select count(*) from relay.machines where user_id='alice'`) != 1 ||
		e.count(`select count(*) from relay.machines where id=$1`, old.Machine) != 0 {
		t.Fatal("the removal was not applied before the link")
	}
	if n := e.apply(); n != 0 {
		t.Fatalf("the sweep found %d commands left", n)
	}
}

func TestLinkLimitCountsAnIPv6BlockAsOneCaller(t *testing.T) {
	e := newEnv(t)
	e.svc.ClientIPHeader = "CF-Connecting-IP"
	from := func(addr string) int {
		t.Helper()
		b, _ := json.Marshal(checkin.LinkRequest{Name: "Box", Platform: "linux/amd64"})
		req, _ := http.NewRequest("POST", e.ts.URL+"/v1/link", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("CF-Connecting-IP", addr)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	// Addresses that differ only in their last 64 bits are one caller, allowed 20 links.
	for i := 1; i <= 21; i++ {
		want := http.StatusCreated
		if i == 21 {
			want = http.StatusTooManyRequests
		}
		if code := from(fmt.Sprintf("2001:db8:1:2:%x::%x", i, i)); code != want {
			t.Fatalf("link %d from one /64: %d, want %d", i, code, want)
		}
	}
	if code := from("2001:db8:1:3::1"); code != http.StatusCreated {
		t.Fatalf("link from another /64: %d", code)
	}
}

func TestLimitKey(t *testing.T) {
	for addr, want := range map[string]string{
		"192.0.2.7":            "192.0.2.7",
		"::ffff:192.0.2.7":     "192.0.2.7",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff::1": "2001:db8:1:2::/64",
		"2001:db8:1:3::1":      "2001:db8:1:3::/64",
		"not an address":       "not an address",
	} {
		if got := limitKey(addr); got != want {
			t.Errorf("limitKey(%q) = %q, want %q", addr, got, want)
		}
	}
}

func TestASweepAppliesMoreThanOneBatch(t *testing.T) {
	e := newEnv(t)
	e.sql(`insert into commands(user_id, kind) select 'alice', 'revoke_all' from generate_series(1, 150)`)
	if n := e.apply(); n != 150 {
		t.Fatalf("one sweep applied %d of 150 commands", n)
	}
	if n := e.count(`select count(*) from ready_commands`); n != 0 {
		t.Fatalf("%d commands left ready", n)
	}
}
