package app

import (
	"database/sql"
	"mime/multipart"
	"net/http"
	"strings"
)

const maxEventImageBytes = 12 << 20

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
		writeError(w, http.StatusBadRequest, "invalid image upload")
		return
	}
	file, header, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "image file is required")
		return
	}
	defer file.Close()

	contentType := imageContentType(header)
	if contentType == "" {
		writeError(w, http.StatusBadRequest, "image must be jpeg, png, webp, or gif")
		return
	}
	if header.Size <= 0 || header.Size > maxEventImageBytes {
		writeError(w, http.StatusBadRequest, "image is too large")
		return
	}

	imageURL, err := a.media.UploadEventImage(r.Context(), event.ID, header.Filename, contentType, file, header.Size)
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
		writeEventChangeError(w, err, "could not load event")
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
		writeEventChangeError(w, err, "could not attach image")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "could not attach image")
		return
	}
	writeJSON(w, http.StatusOK, a.eventDTOFromRow(locked.eventRow))
}

func imageContentType(header *multipart.FileHeader) string {
	contentType := strings.ToLower(strings.TrimSpace(header.Header.Get("Content-Type")))
	switch contentType {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
		return contentType
	default:
		return ""
	}
}
