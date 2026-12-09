package store

import (
	"strings"
	"time"
)

// Summary holds totals for a time window.
type Summary struct {
	Requests     int64   `json:"requests"`
	Errors       int64   `json:"errors"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CachedTokens int64   `json:"cached_tokens"`
	CostUSD      float64 `json:"cost_usd"`
	P50LatencyMS int64   `json:"p50_latency_ms"`
	P95LatencyMS int64   `json:"p95_latency_ms"`
	P50TTFTMS    int64   `json:"p50_ttft_ms"`
}

// Point is one day for one provider.
type Point struct {
	Day          string  `json:"day"`
	Provider     string  `json:"provider"`
	Requests     int64   `json:"requests"`
	Errors       int64   `json:"errors"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CostUSD      float64 `json:"cost_usd"`
}

// Group is usage per key or per model.
type Group struct {
	Key          string  `json:"key"`
	Label        string  `json:"label"`
	Provider     string  `json:"provider,omitempty"`
	Requests     int64   `json:"requests"`
	Errors       int64   `json:"errors"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CostUSD      float64 `json:"cost_usd"`
	AvgLatencyMS int64   `json:"avg_latency_ms"`
	LastUsed     int64   `json:"last_used"`
}

// LogRow is one row of the request log for the dashboard.
type LogRow struct {
	ID           int64   `json:"id"`
	TS           int64   `json:"ts"`
	KeyID        string  `json:"key_id"`
	KeyName      string  `json:"key_name"`
	Provider     string  `json:"provider"`
	Model        string  `json:"model"`
	Endpoint     string  `json:"endpoint"`
	Status       int     `json:"status"`
	ErrorType    string  `json:"error_type"`
	ErrorMessage string  `json:"error_message"`
	LatencyMS    int64   `json:"latency_ms"`
	TTFTMS       int64   `json:"ttft_ms"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CostUSD      float64 `json:"cost_usd"`
	SessionID    string  `json:"session_id"`
	Streamed     bool    `json:"streamed"`
	ToolCalls    int     `json:"tool_calls"`
}

// LogFilter narrows the log query.
type LogFilter struct {
	KeyID, Provider, Model string
	ErrorsOnly             bool
	Limit, Offset          int
}

func (s *Store) Summary(since time.Time) (*Summary, error) {
	var x Summary
	ms := since.UnixMilli()
	err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(status>=400),0), COALESCE(SUM(input_tokens),0),
		COALESCE(SUM(output_tokens),0), COALESCE(SUM(cached_tokens),0), COALESCE(SUM(cost_usd),0)
		FROM requests WHERE ts>=?`, ms).Scan(&x.Requests, &x.Errors, &x.InputTokens, &x.OutputTokens, &x.CachedTokens, &x.CostUSD)
	if err != nil {
		return nil, err
	}
	x.P50LatencyMS = s.percentile("latency_ms", ms, 0.5)
	x.P95LatencyMS = s.percentile("latency_ms", ms, 0.95)
	x.P50TTFTMS = s.percentile("ttft_ms", ms, 0.5)
	return &x, nil
}

func (s *Store) percentile(col string, sinceMS int64, p float64) int64 {
	var n int64
	cond := "ts>=? AND status<400"
	if col == "ttft_ms" {
		cond += " AND ttft_ms>0"
	}
	if s.db.QueryRow(`SELECT COUNT(*) FROM requests WHERE `+cond, sinceMS).Scan(&n) != nil || n == 0 {
		return 0
	}
	off := int64(float64(n-1) * p)
	var v int64
	_ = s.db.QueryRow(`SELECT `+col+` FROM requests WHERE `+cond+` ORDER BY `+col+` LIMIT 1 OFFSET ?`, sinceMS, off).Scan(&v)
	return v
}

// Timeseries returns per-day, per-provider totals in local time.
func (s *Store) Timeseries(since time.Time) ([]Point, error) {
	rows, err := s.db.Query(`SELECT date(ts/1000,'unixepoch','localtime') d, provider, COUNT(*), SUM(status>=400),
		SUM(input_tokens), SUM(output_tokens), SUM(cost_usd)
		FROM requests WHERE ts>=? GROUP BY d, provider ORDER BY d`, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Point
	for rows.Next() {
		var p Point
		if err := rows.Scan(&p.Day, &p.Provider, &p.Requests, &p.Errors, &p.InputTokens, &p.OutputTokens, &p.CostUSD); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// UsageBy groups usage by "key" or "model".
func (s *Store) UsageBy(dim string, since time.Time) ([]Group, error) {
	sel := `key_id, MAX(key_name), ''`
	group := `key_id`
	if dim == "model" {
		sel = `model, model, MAX(provider)`
		group = `model`
	}
	rows, err := s.db.Query(`SELECT `+sel+`, COUNT(*), SUM(status>=400), SUM(input_tokens), SUM(output_tokens),
		SUM(cost_usd), CAST(AVG(latency_ms) AS INTEGER), MAX(ts)
		FROM requests WHERE ts>=? GROUP BY `+group+` ORDER BY COUNT(*) DESC`, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Group
	for rows.Next() {
		var g Group
		if err := rows.Scan(&g.Key, &g.Label, &g.Provider, &g.Requests, &g.Errors, &g.InputTokens, &g.OutputTokens,
			&g.CostUSD, &g.AvgLatencyMS, &g.LastUsed); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Logs returns recent requests, newest first.
func (s *Store) Logs(f LogFilter) ([]LogRow, error) {
	var where []string
	var args []any
	if f.KeyID != "" {
		where = append(where, "key_id=?")
		args = append(args, f.KeyID)
	}
	if f.Provider != "" {
		where = append(where, "provider=?")
		args = append(args, f.Provider)
	}
	if f.Model != "" {
		where = append(where, "model=?")
		args = append(args, f.Model)
	}
	if f.ErrorsOnly {
		where = append(where, "status>=400")
	}
	q := `SELECT id,ts,key_id,key_name,provider,model,endpoint,status,error_type,error_message,latency_ms,ttft_ms,
		input_tokens,output_tokens,cost_usd,session_id,streamed,tool_calls FROM requests`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	q += ` ORDER BY ts DESC, id DESC LIMIT ? OFFSET ?`
	args = append(args, f.Limit, f.Offset)
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LogRow
	for rows.Next() {
		var r LogRow
		var streamed int
		if err := rows.Scan(&r.ID, &r.TS, &r.KeyID, &r.KeyName, &r.Provider, &r.Model, &r.Endpoint, &r.Status, &r.ErrorType,
			&r.ErrorMessage, &r.LatencyMS, &r.TTFTMS, &r.InputTokens, &r.OutputTokens, &r.CostUSD, &r.SessionID, &streamed,
			&r.ToolCalls); err != nil {
			return nil, err
		}
		r.Streamed = streamed == 1
		out = append(out, r)
	}
	return out, rows.Err()
}
