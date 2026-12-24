package app

import (
	"bytes"
	"database/sql"
	"errors"
	"io"
	"net/http"
)

const maxEventImageBytes = 12 << 20

// A picture from another server would tell that server who looks at the page, and could
// change after the event was checked.
var errPictureAddress = refuse(http.StatusBadRequest, "Upload the picture. An address of a picture elsewhere does not work.")

func (a *App) handleUploadEventImage(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeError(w, http.StatusInternalServerError, "database unavailable")
		return
	}
	if a.mediaErr != nil || a.media == nil {
		message := "media storage is not configured"
		if a.mediaErr != nil {
			message = a.mediaErr.Error()
		}
		writeError(w, http.StatusServiceUnavailable, message)
		return
	}

	event, err := a.loadEventDetails(r.Context(), r.PathValue("eventID"))
	if err != nil {
		writeError(w, http.StatusNotFound, "event not found")
		return
	}
	if _, _, ok := a.requireCoordinator(r, event.WorkspaceID); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if !lifecycleFromEventRow(event).CanEdit() {
		writeError(w, http.StatusConflict, "event is closed")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxEventImageBytes)
	if err := r.ParseMultipartForm(maxEventImageBytes); err != nil {
		if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "The picture can have at most 12 MB.")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid image upload")
		return
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "image file is required")
		return
	}
	defer file.Close()

	raw, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid image upload")
		return
	}
	picture, contentType, err := cleanPicture(raw)
	if err != nil {
		writeCommandError(w, err, "could not read image")
		return
	}

	imageURL, err := a.media.UploadEventImage(r.Context(), event.ID, contentType, bytes.NewReader(picture), int64(len(picture)))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not upload image")
		return
	}

	// The upload can take a while, so permission and status are checked again on
	// the locked row. A refused image stays unused in the bucket.
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not start transaction")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	locked, err := a.lockEvent(r.Context(), tx, event.ID)
	if err != nil {
		writeCommandError(w, err, "could not load event")
		return
	}
	if _, _, ok := a.requireCoordinatorWith(r, tx, locked.WorkspaceID); !ok {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	if _, err := locked.edit(r.Context(), func(next *eventRow) error {
		next.ImageURL = sql.NullString{String: imageURL, Valid: true}
		return nil
	}); err != nil {
		writeCommandError(w, err, "could not attach image")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not attach image")
		return
	}
	writeJSON(w, http.StatusOK, a.eventDTOFromRow(locked.eventRow))
}
