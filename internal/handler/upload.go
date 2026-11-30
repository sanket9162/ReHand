package handler

import (
	"fmt"
	"net/http"
	"strings"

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

	if len(req.Files) < minImagePerListing {
		_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeValidationFailed, fmt.Sprintf("at least %d file is required", minImagePerListing), "files")
		return
	}

	if len(req.Files) > maxImagePerListing {
		_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeValidationFailed, fmt.Sprintf("maximum %d files allowed", maxImagePerListing), "files")
		return
	}

	keys := make([]string, 0, len(req.Files))
	for _, f := range req.Files {
		ext, ok := AllowedContentTypes[f.ContentType]
		if !ok {
			_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeValidationFailed, "only image/jpeg, image/png, image/webp are allowed", "content_type")
			return
		}

		if f.SizeBytes <= 0 || f.SizeBytes > maxImageBytes {
			_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeValidationFailed, fmt.Sprintf("file size must be between 1 and %d bytes", maxImageBytes), "size_bytes")
			return
		}

		keys = append(keys, mintUploadKey(userID, ext))
	}

	if err := utils.WriteJSON(w, http.StatusOK, map[string]any{
		"user_id": userID,
		"keys":    keys,
	}); err != nil {
		h.logger.Error("failed to write presign response",
			"request_id", reqID,
			"error", err,
		)
	}
}
