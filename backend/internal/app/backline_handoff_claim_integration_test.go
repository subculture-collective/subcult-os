package app

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func (fx backlineHandoffFixture) queuedHandoff(t *testing.T) (announcementID, handoffID string) {
	t.Helper()
	announcementID = fx.scheduledAnnouncement(t)
	created := postJSON(t, fx.app, fx.ownerCookie, fx.path("/announcements/"+announcementID+"/backline-handoff"), map[string]any{"bindingId": fx.bindingID}, http.StatusCreated)
	return announcementID, mustString(t, created.JSON, "id")
}

func TestBacklineOutcomeIsRecordedWhenTheWorkerStops(t *testing.T) {
	fx := newBacklineHandoffFixture(t)
	announcementID, _ := fx.queuedHandoff(t)

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	stopAfterReply := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		response, err := fx.server.Client().Transport.RoundTrip(r)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(response.Body)
		_ = response.Body.Close()
		response.Body = io.NopCloser(bytes.NewReader(body))
		stop()
		return response, err
	})
	report, err := RunBacklineHandoffs(ctx, fx.app.config, fx.app.db, 1, &http.Client{Transport: stopAfterReply})
	if err != nil || report.Accepted != 1 {
		t.Fatalf("report = %+v, err = %v", report, err)
	}
	if handoff := fx.handoff(t, announcementID); handoff["status"] != handoffStatusAccepted || handoff["receiverStatus"] != "accepted" {
		t.Fatalf("handoff = %#v", handoff)
	}
}

// A worker whose lease ran out must not write over the claim that followed an
// operator retry, although both are attempt 1.
func TestBacklineOldClaimCannotOverwriteANewOne(t *testing.T) {
	fx := newBacklineHandoffFixture(t)
	announcementID, handoffID := fx.queuedHandoff(t)

	newClaimSending, oldOutcomeWritten := make(chan struct{}), make(chan struct{})
	newWorker := make(chan BacklineHandoffReport, 1)
	oldSend := roundTripFunc(func(*http.Request) (*http.Response, error) {
		if _, err := fx.app.db.Exec(t.Context(), `update announcement_channel_handoffs set lease_expires_at = now() - interval '1 second' where id = $1`, handoffID); err != nil {
			return nil, err
		}
		fx.runWorker(t) // sweeps the expired lease to uncertain
		postJSON(t, fx.app, fx.ownerCookie, fx.path("/announcements/"+announcementID+"/channel-handoffs/"+handoffID+"/retry"), map[string]any{}, http.StatusOK)
		go func() {
			client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				close(newClaimSending)
				<-oldOutcomeWritten
				return fx.server.Client().Transport.RoundTrip(r)
			})}
			report, err := RunBacklineHandoffs(t.Context(), fx.app.config, fx.app.db, 1, client)
			if err != nil {
				t.Errorf("new worker: %v", err)
			}
			newWorker <- report
		}()
		select {
		case <-newClaimSending:
		case <-t.Context().Done():
		}
		return &http.Response{StatusCode: http.StatusBadRequest, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader([]byte(`{"error":"invalid_payload"}`)))}, nil
	})
	if _, err := RunBacklineHandoffs(t.Context(), fx.app.config, fx.app.db, 1, &http.Client{Transport: oldSend}); err != nil {
		t.Fatal(err)
	}
	if handoff := fx.handoff(t, announcementID); handoff["status"] != handoffStatusSending {
		t.Errorf("old outcome changed the new claim: %#v", handoff)
	}
	close(oldOutcomeWritten)
	if report := <-newWorker; report.Accepted != 1 {
		t.Fatalf("new worker report = %+v", report)
	}
	if handoff := fx.handoff(t, announcementID); handoff["status"] != handoffStatusAccepted {
		t.Fatalf("handoff = %#v", handoff)
	}
}
