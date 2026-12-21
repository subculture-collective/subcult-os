package app

import (
	"strings"
	"testing"
)

func TestProjectionContinuesPastEventsItCannotStore(t *testing.T) {
	profile := func(edit func(*StreamEvent)) StreamEvent {
		event := StreamEvent{Kind: "commit", Operation: "create", DID: "did:plc:a", Collection: "tv.subcult.profile", RKey: "self", CID: "bafy1", Rev: "3jz1", Record: validProfileRecord("Alice")}
		edit(&event)
		return event
	}
	name := func(text string) []byte {
		return []byte(`{"$type":"tv.subcult.profile","displayName":"` + text + `","createdAt":"2026-09-23T00:00:00Z"}`)
	}
	cases := map[string]StreamEvent{
		"escaped NUL":           profile(func(e *StreamEvent) { e.Record = name(`a\u0000b`) }),
		"raw NUL":               profile(func(e *StreamEvent) { e.Record = name("a\x00b") }),
		"lone surrogate":        profile(func(e *StreamEvent) { e.Record = name(`\ud800`) }),
		"invalid UTF-8":         profile(func(e *StreamEvent) { e.Record = name("a\xffb") }),
		"cut inside a letter":   profile(func(e *StreamEvent) { e.Record = []byte("{" + strings.Repeat("é", projectionQuarantinePayloadBytes)) }),
		"NUL in key":            profile(func(e *StreamEvent) { e.RKey = "a\x00b" }),
		"NUL in deleted key":    profile(func(e *StreamEvent) { e.Operation, e.RKey = "delete", "a\x00b" }),
		"key too long to index": profile(func(e *StreamEvent) { e.RKey = unrepetitiveText(20000) }),
		"NUL in version":        profile(func(e *StreamEvent) { e.CID = "a\x00b" }),
		"unknown operation":     profile(func(e *StreamEvent) { e.Operation = "merge" }),
		"unknown kind":          {Kind: "labels", DID: "did:plc:a"},
		"NUL in account":        {Kind: "account", DID: "a\x00b", AccountStatus: "deleted"},
	}
	p := newProjectionTestProcessor(t)
	for label, bad := range cases {
		t.Run(label, func(t *testing.T) {
			if _, err := p.db.Exec(t.Context(), `truncate at_projection_records, at_projection_quarantine, at_projection_cursor`); err != nil {
				t.Fatal(err)
			}
			bad.Cursor = "10"
			good := profile(func(e *StreamEvent) { e.Cursor, e.RKey = "11", "next" })
			stats, err := p.Run(t.Context(), NewMemoryStreamSource([]StreamEvent{bad, good}), ProjectionRunOptions{})
			if err != nil || stats.Quarantined != 1 || stats.Stored != 1 {
				t.Fatalf("stats=%+v err=%v", stats, err)
			}
			if cursor, err := p.LoadCursor(t.Context()); err != nil || cursor != "11" {
				t.Fatalf("cursor=%q err=%v", cursor, err)
			}
			if records, rejected := countRows(t, p, "at_projection_records"), countRows(t, p, "at_projection_quarantine"); records != 1 || rejected != 1 {
				t.Fatalf("records=%d quarantined=%d", records, rejected)
			}
			var longest int
			if err := p.db.QueryRow(t.Context(), `select max(greatest(octet_length(uri), octet_length(reason), octet_length(payload))) from at_projection_quarantine`).Scan(&longest); err != nil || longest > projectionQuarantinePayloadBytes+20 {
				t.Fatalf("longest quarantined text=%d err=%v", longest, err)
			}
		})
	}
}

// unrepetitiveText does not compress, so PostgreSQL cannot fit it in an index.
func unrepetitiveText(length int) string {
	var text strings.Builder
	state := uint32(1)
	for text.Len() < length {
		state = state*1664525 + 1013904223
		text.WriteByte("abcdefghijklmnopqrstuvwxyz234567"[state>>27])
	}
	return text.String()
}

func TestProjectionHidesAccountsWithAnyOtherStatus(t *testing.T) {
	p := newProjectionTestProcessor(t)
	const uri = "at://did:plc:a/tv.subcult.profile/self"
	apply := func(event StreamEvent, want string) {
		t.Helper()
		event.DID = "did:plc:a"
		if _, err := p.ProcessEvent(t.Context(), event, nil); err != nil {
			t.Fatal(err)
		}
		var status string
		if err := p.db.QueryRow(t.Context(), `select status from at_projection_records where uri = $1`, uri).Scan(&status); err != nil || status != want {
			t.Fatalf("after %q %q: status=%q want=%q err=%v", event.Operation, event.AccountStatus, status, want, err)
		}
	}
	commit := StreamEvent{Cursor: "1", Kind: "commit", Operation: "create", Collection: "tv.subcult.profile", RKey: "self", CID: "bafy1", Rev: "3jz1", Record: validProfileRecord("Alice")}
	apply(commit, "active")
	for _, status := range []string{"throttled", "desynchronized", "something-new"} {
		apply(StreamEvent{Cursor: "2", Kind: "account", AccountStatus: status}, "unavailable")
		apply(StreamEvent{Cursor: "3", Kind: "account", AccountStatus: "active"}, "active")
	}
	commit.Operation = "delete"
	apply(commit, "deleted")
	apply(StreamEvent{Cursor: "4", Kind: "account", AccountStatus: "deactivated"}, "deleted")
	apply(StreamEvent{Cursor: "5", Kind: "account", AccountStatus: "active"}, "deleted")
}
