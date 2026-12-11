package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// TestOpenAddsStartedColumn opens a database made before requests had a
// started column, as v0.1 left it.
func TestOpenAddsStartedColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE requests (
		id INTEGER PRIMARY KEY AUTOINCREMENT, ts INTEGER NOT NULL, key_id TEXT NOT NULL, key_name TEXT NOT NULL,
		provider TEXT NOT NULL, model TEXT NOT NULL, endpoint TEXT NOT NULL, status INTEGER NOT NULL,
		error_type TEXT NOT NULL DEFAULT '', error_message TEXT NOT NULL DEFAULT '', latency_ms INTEGER NOT NULL,
		ttft_ms INTEGER NOT NULL DEFAULT 0, input_tokens INTEGER NOT NULL DEFAULT 0, output_tokens INTEGER NOT NULL DEFAULT 0,
		cached_tokens INTEGER NOT NULL DEFAULT 0, cost_usd REAL NOT NULL DEFAULT 0, session_id TEXT NOT NULL DEFAULT '',
		streamed INTEGER NOT NULL DEFAULT 0, tool_calls INTEGER NOT NULL DEFAULT 0, prompt TEXT NOT NULL DEFAULT '',
		response TEXT NOT NULL DEFAULT '');
		INSERT INTO requests(ts,key_id,key_name,provider,model,endpoint,status,latency_ms) VALUES(1,'k','n','p','m','e',200,1);`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	for i := 0; i < 2; i++ { // opening again must not try to add it twice
		st, err := Open(path)
		if err != nil {
			t.Fatalf("open %d: %v", i+1, err)
		}
		if err := st.LogRequest(&Request{TS: time.UnixMilli(2), KeyID: "k", Started: true}); err != nil {
			t.Fatal(err)
		}
		// The old row has no start recorded; it is not counted.
		if got, err := st.RunStarts("k", time.UnixMilli(0)); err != nil || len(got) != i+1 {
			t.Fatalf("open %d: RunStarts = %v, %v", i+1, got, err)
		}
		st.Close()
	}
}

func TestRunStarts(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().Truncate(time.Millisecond)
	for _, r := range []Request{
		{TS: now.Add(-2 * time.Hour), KeyID: "k", Started: true},    // too old
		{TS: now.Add(-30 * time.Minute), KeyID: "k", Started: true}, // counted
		{TS: now.Add(-20 * time.Minute), KeyID: "k"},                // refused before it ran
		{TS: now.Add(-10 * time.Minute), KeyID: "other", Started: true},
		{TS: now.Add(-5 * time.Minute), KeyID: "k", Started: true}, // counted
	} {
		r.Provider, r.Model, r.Endpoint = "p", "m", "e"
		if err := st.LogRequest(&r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := st.RunStarts("k", now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !got[0].Equal(now.Add(-30*time.Minute)) || !got[1].Equal(now.Add(-5*time.Minute)) {
		t.Fatalf("RunStarts = %v", got)
	}
}
