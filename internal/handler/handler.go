package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/sanket9162/rehand/internal/middleware"
	"github.com/sanket9162/rehand/internal/repository"
	"github.com/sanket9162/rehand/internal/storage"
	"github.com/sanket9162/rehand/internal/utils"
)

type Handler struct {
	Repo    repository.DatabaseRepo
	logger  *slog.Logger
	jwt     *utils.JWT
	storage *storage.Client
}

func NewHandler(repo repository.DatabaseRepo, logger *slog.Logger, jwt *utils.JWT, storage *storage.Client) *Handler {
	return &Handler{
		Repo:    repo,
		logger:  logger,
		jwt:     jwt,
		storage: storage,
	}
}

func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	if err := h.Repo.Ping(r.Context()); err != nil {
		h.logger.Error("healthcheck database ping failed",
			"request_id", middleware.GetRequestID(r.Context()),
			"error", err,
		)
		_ = utils.ErrorJSON(w, http.StatusServiceUnavailable, utils.CodeInternalError, "database unavailable")
		return
	}

	if err := utils.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"}); err != nil {
		h.logger.Error("failed to write healthcheck response",
			"request_id", middleware.GetRequestID(r.Context()),
			"error", err,
		)
	}
}

func (h *Handler) NotFound(w http.ResponseWriter, r *http.Request) {
	if err := utils.ErrorJSON(w, http.StatusNotFound, utils.CodeNotFound, "route not found"); err != nil {
		h.logger.Error("failed to write not found response",
			"request_id", middleware.GetRequestID(r.Context()),
			"error", err,
		)
	}
}

func (h *Handler) MethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	if err := utils.ErrorJSON(w, http.StatusMethodNotAllowed, utils.CodeMethodNotAllowed, "method not allowed"); err != nil {
		h.logger.Error("failed to write method not allowed response",
			"request_id", middleware.GetRequestID(r.Context()),
			"error", err,
		)
	}
}

func (h *Handler) readAndValidate(w http.ResponseWriter, r *http.Request, dst any, reqID string, normalize ...func()) bool {
	if err := utils.ReadJSON(w, r, dst); err != nil {
		_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeMalformedJSON, err.Error())
		return false
	}

	for _, fn := range normalize {
		fn()
	}

	if err := utils.ValidateStruct(dst); err != nil {
		var valErr *utils.ValidationError
		if errors.As(err, &valErr) {
			_ = utils.ErrorJSON(w, http.StatusBadRequest, utils.CodeValidationFailed, valErr.Message, valErr.Field)
			return false
		}
		h.logger.Error("unexpected validation error", "request_id", reqID, "error", err)
		_ = utils.ErrorJSON(w, http.StatusInternalServerError, utils.CodeInternalError, "internal server error")
		return false
	}

	return true
}
