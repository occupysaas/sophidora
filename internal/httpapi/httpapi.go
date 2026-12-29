// Package httpapi holds what every API handler needs: reading and writing
// JSON, and answering with errors.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

const maxBody = 1 << 20

// Error is an answer other than success. Fields maps field names to messages.
type Error struct {
	Status  int
	Message string
	Fields  map[string]string
}

func (e *Error) Error() string { return e.Message }

// Fail returns an Error with a message.
func Fail(status int, message string) *Error { return &Error{Status: status, Message: message} }

// Invalid returns a 400 for the given fields.
func Invalid(fields map[string]string) *Error {
	return &Error{Status: http.StatusBadRequest, Message: "Some fields need another value.", Fields: fields}
}

// Handle turns a returned error into an answer. Errors other than *Error are
// logged and their text is not sent.
func Handle(h func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			WriteError(w, r, err)
		}
	}
}

// WriteError answers with err.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var known *Error
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &known):
	case errors.As(err, &pg) && (pg.Code == "22021" || pg.Code == "22P05"):
		known = Fail(http.StatusBadRequest, "The request contains characters that can't be stored.")
	case errors.As(err, &pg) && pg.Code == "40P01":
		// PostgreSQL ended one of two requests that waited for each other.
		slog.Warn("two requests blocked each other", "method", r.Method, "path", r.URL.Path, "error", err)
		known = Fail(http.StatusConflict, "Someone else changed this at the same moment. Try again.")
	default:
		if r.Context().Err() == nil {
			slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		}
		known = Fail(http.StatusInternalServerError, "Something went wrong on the server.")
	}
	JSON(w, known.Status, problem{detail{known.Message, known.Fields}})
}

type problem struct {
	Error detail `json:"error"`
}

type detail struct {
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

// JSON answers with body.
func JSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// Read decodes the request body into a T.
func Read[T any](w http.ResponseWriter, r *http.Request) (T, error) {
	var body T
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	err := decoder.Decode(&body)
	if err == nil {
		if _, err = decoder.Token(); err == io.EOF {
			return body, nil
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return body, Fail(http.StatusRequestEntityTooLarge, "The request body is too large.")
	}
	return body, Fail(http.StatusBadRequest, "The request body is not valid JSON for this operation.")
}
