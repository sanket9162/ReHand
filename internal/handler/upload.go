package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/sanket9162/rehand/internal/middleware"
	"github.com/sanket9162/rehand/internal/utils"
)

type PresignRequest struct {
	Files []PresignFile `json:"files" validate:"required,min=1,max=10,dive"`
}

type PresignFile struct {
	ContentType string `json:"content_type" validate:"required"`
	SizeBytes   int64  `json:"size_bytes" validate:"required,gt=0"`
}

type PresignUpload struct {
	UploadURL string    `json:"upload_url"`
	ObjectKey string    `json:"object_key"`
	Expiry    time.Time `json:"expiry"`
}

type PresignResponse struct {
	Uploads []PresignUpload `json:"uploads"`
}

func (h *Handler) Presign(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())

	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		_ = utils.ErrorJSON(w, http.StatusUnauthorized, utils.CodeUnauthenticated, "unauthorized")
		return
	}

	var req PresignRequest
	if !h.readAndValidate(w, r, &req, reqID, func() {
		for i := range req.Files {
			req.Files[i].ContentType = strings.ToLower(strings.TrimSpace(req.Files[i].ContentType))
		}
	}) {
		return
	}

	uploads := make([]PresignUpload, 0, len(req.Files))
	for _, f := range req.Files {
		ext, ok := AllowedContentTypes[f.ContentType]
		if !ok {
			_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeValidationFailed, "only image/jpeg, image/png, image/webp are allowed", "content_type")
			return
		}

		if f.SizeBytes > maxImageBytes {
			_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeValidationFailed, fmt.Sprintf("file size must not exceed %d bytes", maxImageBytes), "size_bytes")
			return
		}

		key := mintUploadKey(userID, ext)

		url, err := h.storage.PresignUpload(r.Context(), key, f.ContentType, f.SizeBytes, presignTTL)
		if err != nil {
			h.logger.Error("failed to generate presign url",
				"request_id", reqID,
				"error", err,
			)
			_ = utils.ErrorJSON(w, http.StatusInternalServerError, utils.CodeInternalError, "unable to generate presign url")
			return
		}

		uploads = append(uploads, PresignUpload{
			UploadURL: url,
			ObjectKey: key,
			Expiry:    time.Now().UTC().Add(presignTTL),
		})

	}

	if err := utils.WriteJSON(w, http.StatusOK, PresignResponse{Uploads: uploads}); err != nil {
		h.logger.Error("failed to write presign response",
			"request_id", reqID,
			"error", err,
		)
	}
}
