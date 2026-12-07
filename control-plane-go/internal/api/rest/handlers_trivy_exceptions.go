package rest

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ai-devops/control-plane/internal/auth"
	"github.com/ai-devops/control-plane/internal/database"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const maxTrivyDecisionBytes = 16 << 10

type trivyDecisionInput struct {
	FindingID string    `json:"finding_id"`
	Reason    string    `json:"reason"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (api *API) getTrivyExceptions(w http.ResponseWriter, r *http.Request) {
	history, ok := api.readTrivyExceptions(w, r)
	if ok {
		respondJSON(w, http.StatusOK, history)
	}
}

func (api *API) readTrivyExceptions(w http.ResponseWriter, r *http.Request) (database.TrivyExceptionsPage, bool) {
	assetID, err := uuid.Parse(chi.URLParam(r, "assetId"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Image not found")
		return database.TrivyExceptionsPage{}, false
	}
	page, err := parseInventoryPage(r.URL.Query().Get("page"), database.TrivyExceptionPageSize)
	if err != nil {
		respondError(w, http.StatusBadRequest, "Invalid exception page")
		return database.TrivyExceptionsPage{}, false
	}
	user := auth.GetUserFromContext(r.Context())
	history, err := api.db.ListTrivyExceptions(r.Context(), assetID.String(), user.TenantID, readViewerID(user), page)
	return history, !writeTrivyExceptionError(w, err)
}

func (api *API) createTrivyException(w http.ResponseWriter, r *http.Request) {
	assetID, err := uuid.Parse(chi.URLParam(r, "assetId"))
	if err != nil {
		respondError(w, http.StatusNotFound, "Image not found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxTrivyDecisionBytes)
	var input trivyDecisionInput
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err = decoder.Decode(&input)
	if err == nil {
		var extra json.RawMessage
		err = decoder.Decode(&extra)
		if errors.Is(err, io.EOF) {
			err = nil
		} else if err == nil {
			err = errors.New("expected a single exception decision")
		}
	}
	if err != nil {
		var limitError *http.MaxBytesError
		if errors.As(err, &limitError) {
			respondError(w, http.StatusRequestEntityTooLarge, "Exception request is too large")
		} else {
			respondError(w, http.StatusBadRequest, "Invalid exception request")
		}
		return
	}
	key, err := input.validate()
	if err != nil {
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}
	record, err := api.db.CreateTrivyException(r.Context(), assetID.String(), key,
		auth.GetUserFromContext(r.Context()), input.Reason, input.ExpiresAt)
	if writeTrivyExceptionError(w, err) {
		return
	}
	respondJSON(w, http.StatusCreated, record)
}

func (api *API) revokeTrivyException(w http.ResponseWriter, r *http.Request) {
	assetID, assetErr := uuid.Parse(chi.URLParam(r, "assetId"))
	exceptionID, exceptionErr := uuid.Parse(chi.URLParam(r, "exceptionId"))
	if assetErr != nil || exceptionErr != nil {
		respondError(w, http.StatusNotFound, "Image exception not found")
		return
	}
	err := api.db.RevokeTrivyException(r.Context(), assetID.String(), exceptionID.String(), auth.GetUserFromContext(r.Context()))
	if writeTrivyExceptionError(w, err) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (input *trivyDecisionInput) validate() ([]byte, error) {
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Reason == "" || !utf8.ValidString(input.Reason) || utf8.RuneCountInString(input.Reason) > 1000 ||
		strings.ContainsRune(input.Reason, 0) {
		return nil, errors.New("Provide an exception reason of up to 1000 characters")
	}
	if !input.ExpiresAt.After(time.Now()) {
		return nil, database.ErrTrivyExceptionExpiry
	}
	if len(input.FindingID) != 64 {
		return nil, errors.New("Invalid finding ID")
	}
	key, err := hex.DecodeString(input.FindingID)
	if err != nil {
		return nil, errors.New("Invalid finding ID")
	}
	return key, nil
}

func writeTrivyExceptionError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, pgx.ErrNoRows):
		respondError(w, http.StatusNotFound, "Image finding or exception not found")
	case errors.Is(err, database.ErrTrivyExceptionExists):
		respondError(w, http.StatusConflict, "An active exception already exists")
	case errors.Is(err, database.ErrTrivyExceptionExpiry):
		respondError(w, http.StatusBadRequest, "Exception expiry must be in the future")
	default:
		log.Printf("read or update Trivy exception: %v", err)
		respondError(w, http.StatusInternalServerError, "Failed to process exception")
	}
	return true
}
