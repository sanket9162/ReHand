package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/sanket9162/rehand/internal/middleware"
	"github.com/sanket9162/rehand/internal/models"
	"github.com/sanket9162/rehand/internal/repository"
	"github.com/sanket9162/rehand/internal/storage"
	"github.com/sanket9162/rehand/internal/utils"
)

type ImageSource struct {
	UploadKey string `json:"upload_key"`
	ObjectKey string `json:"object_key"`
	ext       string
}

type createListingRequest struct {
	Title       string   `json:"title" validate:"required"`
	Description string   `json:"description" validate:"required"`
	Price       int64    `json:"price" validate:"required,gt=0"`
	City        string   `json:"city" validate:"required"`
	ImageKeys   []string `json:"image_keys" validate:"omitempty,max=10,unique"`
}

type updateListingRequest struct {
	Title       *string `json:"title" validate:"omitempty,min=1"`
	Description *string `json:"description" validate:"omitempty,min=1"`
	Price       *int64  `json:"price" validate:"omitempty,gt=0"`
	City        *string `json:"city" validate:"omitempty,min=1"`
}

func (h *Handler) GetListings(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())

	listings, err := h.Repo.Listings(r.Context())
	if err != nil {
		h.logger.Error("failed to get listings", "request_id", reqID, "error", err)
		_ = utils.ErrorJSON(w, http.StatusInternalServerError, utils.CodeInternalError, "internal server error")
		return
	}

	if err := utils.WriteJSON(w, http.StatusOK, listings); err != nil {
		h.logger.Error("failed to write listings response", "request_id", reqID, "error", err)
	}
}

func (h *Handler) DeleteListing(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())

	id := chi.URLParam(r, "id")
	if id == "" {
		_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeInvalidID, "id is required", "id")
		return
	}

	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		_ = utils.ErrorJSON(w, http.StatusUnauthorized, utils.CodeUnauthenticated, "unauthorized")
		return
	}

	newId, err := uuid.Parse(id)
	if err != nil {
		_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeInvalidID, "invalid id", "id")
		return
	}

	err = h.Repo.DeleteListing(r.Context(), newId, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			_ = utils.ErrorJSON(w, http.StatusNotFound, utils.CodeNotFound, "listing not found")
			return
		}
		if errors.Is(err, repository.ErrForbidden) {
			_ = utils.ErrorJSON(w, http.StatusForbidden, utils.CodeForbidden, "you do not own this listing")
			return
		}
		h.logger.Error("failed to delete listing", "request_id", reqID, "error", err)
		_ = utils.ErrorJSON(w, http.StatusInternalServerError, utils.CodeInternalError, "internal server error")
		return
	}

	if err := utils.WriteJSON(w, http.StatusOK, map[string]string{"deleted_id": id}); err != nil {
		h.logger.Error("failed to write delete response", "request_id", reqID, "error", err)
	}
}

func (h *Handler) CreateListing(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())

	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		_ = utils.ErrorJSON(w, http.StatusUnauthorized, utils.CodeUnauthenticated, "unauthorized")
		return
	}

	var input createListingRequest
	if !h.readAndValidate(w, r, &input, reqID, func() {
		input.Title = strings.TrimSpace(input.Title)
		input.Description = strings.TrimSpace(input.Description)
		input.City = strings.TrimSpace(input.City)
		for i := range input.ImageKeys {
			input.ImageKeys[i] = strings.TrimSpace(input.ImageKeys[i])
		}
	}) {
		return
	}

	source := make([]ImageSource, 0, len(input.ImageKeys))
	listingID := uuid.New()
	for _, key := range input.ImageKeys {
		imageID, ext, err := parseUploadKeys(key, userID)
		if err != nil {
			h.logger.Error("failed to parse image key", "request_id", reqID, "error", err)
			_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeBadRequest, "failed to parse image key", "image_key")
			return
		}

		source = append(source, ImageSource{
			UploadKey: key,
			ObjectKey: mintFinalObjectKey(listingID, imageID, ext),
			ext:       ext,
		})

	}

	for _, s := range source {
		contentLength, contentType, err := h.storage.HeadObject(r.Context(), s.UploadKey)
		if errors.Is(err, storage.ErrNotFound) {
			h.logger.Error("failed to head image key", "request_id", reqID, "upload_key", s.UploadKey, "error", err)
			_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeBadRequest, "one of the image key is invalid", "image_key")
			return
		}

		if err != nil {
			h.logger.Error("internal server error", "request_id", reqID, "upload_key", s.UploadKey, "error", err)
			_ = utils.ErrorJSON(w, http.StatusInternalServerError, utils.CodeInternalError, "internal server error")
			return
		}

		if contentLength <= 0 || contentLength > maxImageBytes {
			h.logger.Error("one of the image size is invalid", "request_id", reqID, "upload_key", s.UploadKey, "content_length", contentLength)
			_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeBadRequest, "one of the image size is invalid", "image_key")
			return
		}

		normalizedType := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
		expectedExt, ok := AllowedContentTypes[normalizedType]
		if !ok || expectedExt != s.ext {
			h.logger.Error("one of the image content type is invalid", "request_id", reqID, "upload_key", s.UploadKey, "content_type", contentType)
			_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeBadRequest, "one of the image content type is invalid", "image_key")
			return
		}

	}

	images := make([]repository.CreateListingImage, 0, len(source))
	for i, s := range source {
		images = append(images, repository.CreateListingImage{
			ObjectKey: s.ObjectKey,
			Position:  int16(i),
		})
	}

	var jobPayload []byte
	if len(source) > 0 {
		var err error
		jobPayload, err = json.Marshal(map[string]any{
			"listing_id": listingID,
			"images":     source,
		})
		if err != nil {
			h.logger.Error("failed to marshal job payload", "request_id", reqID, "error", err)
			_ = utils.ErrorJSON(w, http.StatusInternalServerError, utils.CodeInternalError, "internal server error")
			return
		}
	}

	listing := &models.Listing{
		ID:          listingID,
		UserID:      userID,
		Title:       input.Title,
		Description: input.Description,
		Price:       input.Price,
		City:        input.City,
	}

	created, err := h.Repo.CreateListingWithImages(r.Context(), repository.CreateListingParams{
		Listing:    listing,
		Images:     images,
		JobKind:    "process_listing_images",
		JobPayload: jobPayload,
	})
	if err != nil {
		h.logger.Error("failed to create listing", "request_id", reqID, "error", err)
		_ = utils.ErrorJSON(w, http.StatusInternalServerError, utils.CodeInternalError, "internal server error")
		return
	}
	headers := http.Header{"Location": {"/listings/" + created.ID.String()}}

	if err := utils.WriteJSON(w, http.StatusCreated, created, headers); err != nil {
		h.logger.Error("failed to write create listing response", "request_id", reqID, "error", err)
	}
}

func (h *Handler) GetListingByID(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeInvalidID, "invalid id", "id")
		return
	}
	listing, err := h.Repo.GetListingByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			_ = utils.ErrorJSON(w, http.StatusNotFound, utils.CodeNotFound, "listing not found")
			return
		}
		h.logger.Error("failed to get listing", "request_id", reqID, "error", err)
		_ = utils.ErrorJSON(w, http.StatusInternalServerError, utils.CodeInternalError, "internal server error")
		return
	}
	if err := utils.WriteJSON(w, http.StatusOK, listing); err != nil {
		h.logger.Error("failed to write listing response", "request_id", reqID, "error", err)
	}
}
func (h *Handler) UpdateListing(w http.ResponseWriter, r *http.Request) {
	reqID := middleware.GetRequestID(r.Context())
	userID, ok := middleware.GetUserID(r.Context())
	if !ok {
		_ = utils.ErrorJSON(w, http.StatusUnauthorized, utils.CodeUnauthenticated, "unauthorized")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeInvalidID, "invalid id", "id")
		return
	}
	var input updateListingRequest
	if !h.readAndValidate(w, r, &input, reqID, func() {
		input.Title = trimPtr(input.Title)
		input.Description = trimPtr(input.Description)
		input.City = trimPtr(input.City)
	}) {
		return
	}

	if input.Title == nil && input.Description == nil && input.Price == nil && input.City == nil {
		_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeValidationFailed, "at least one field is required to update")
		return
	}

	existing, err := h.Repo.GetListingByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			_ = utils.ErrorJSON(w, http.StatusNotFound, utils.CodeNotFound, "listing not found")
			return
		}
		h.logger.Error("failed to load listing for update", "request_id", reqID, "error", err)
		_ = utils.ErrorJSON(w, http.StatusInternalServerError, utils.CodeInternalError, "internal server error")
		return
	}
	if existing.UserID != userID {
		_ = utils.ErrorJSON(w, http.StatusForbidden, utils.CodeForbidden, "you do not own this listing")
		return
	}
	if input.Title != nil {
		existing.Title = *input.Title
	}
	if input.Description != nil {
		existing.Description = *input.Description
	}
	if input.Price != nil {
		existing.Price = *input.Price
	}
	if input.City != nil {
		existing.City = *input.City
	}
	updated, err := h.Repo.UpdateListing(r.Context(), existing)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			_ = utils.ErrorJSON(w, http.StatusNotFound, utils.CodeNotFound, "listing not found")
			return
		}
		h.logger.Error("failed to update listing", "request_id", reqID, "error", err)
		_ = utils.ErrorJSON(w, http.StatusInternalServerError, utils.CodeInternalError, "internal server error")
		return
	}
	if err := utils.WriteJSON(w, http.StatusOK, updated); err != nil {
		h.logger.Error("failed to write update listing response", "request_id", reqID, "error", err)
	}
}

func trimPtr(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	return &trimmed
}
