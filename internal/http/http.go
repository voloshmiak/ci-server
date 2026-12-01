package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const maxBodySize = 1 << 20

func readJSON[T any](rw http.ResponseWriter, r *http.Request) (T, error) {
	var v T
	r.Body = http.MaxBytesReader(rw, r.Body, maxBodySize)
	err := json.NewDecoder(r.Body).Decode(&v)
	return v, err
}

func writeJSON(rw http.ResponseWriter, r *http.Request, status int, v any) {
	rw.Header().Set("Content-Type", "application/json")
	rw.WriteHeader(status)
	if err := json.NewEncoder(rw).Encode(v); err != nil {
		logRequestError(r, "encode response", err)
	}
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeError(rw http.ResponseWriter, r *http.Request, status int, msg string) {
	rw.Header().Set("X-Content-Type-Options", "nosniff")
	writeJSON(rw, r, status, errorResponse{Error: msg})
}

type wireFields map[usecase.Field]string

func validationMessage(err error, fields wireFields) string {
	if fe, ok := errors.AsType[*usecase.FieldError](err); ok {
		if name, ok := fields[fe.Field]; ok {
			return name + ": " + fe.Err.Error()
		}
	}
	return err.Error()
}

func writeInvalidBody(rw http.ResponseWriter, r *http.Request, err error) {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeError(rw, r, http.StatusRequestEntityTooLarge, "request body too large")
		return
	}
	writeError(rw, r, http.StatusBadRequest, "invalid request body")
}

func writeInternalError(rw http.ResponseWriter, r *http.Request, err error) {
	logRequestError(r, "internal error", err)
	writeError(rw, r, http.StatusInternalServerError, "internal server error")
}

const (
	msgNameTaken        = "project name already exists"
	msgHasDependents    = "project has dependents"
	msgBuildActive      = "project has an active build"
	msgInvalidProductID = "invalid product id"
	msgProductNotFound  = "product not found"
)

var projectFields = wireFields{
	usecase.FieldName:      "name",
	usecase.FieldRepoURL:   "repoUrl",
	usecase.FieldBranch:    "branch",
	usecase.FieldDependsOn: "dependsOn",
}

func writeDomainError(rw http.ResponseWriter, r *http.Request, err error, notFoundMsg string) {
	switch {
	case errors.Is(err, project.ErrValidation):
		writeError(rw, r, http.StatusBadRequest, validationMessage(err, projectFields))
	case errors.Is(err, project.ErrUnknownDependency):
		writeError(rw, r, http.StatusBadRequest, validationMessage(err, projectFields))
	case errors.Is(err, project.ErrNameTaken):
		writeError(rw, r, http.StatusConflict, msgNameTaken)
	case errors.Is(err, project.ErrCycle):
		writeError(rw, r, http.StatusConflict, err.Error())
	case errors.Is(err, project.ErrHasDependents):
		writeError(rw, r, http.StatusConflict, msgHasDependents)
	case errors.Is(err, project.ErrBuildActive):
		writeError(rw, r, http.StatusConflict, msgBuildActive)
	case errors.Is(err, usecase.ErrAlreadyActive):
		writeError(rw, r, http.StatusConflict, msgRunActive)
	case errors.Is(err, project.ErrNotFound):
		writeError(rw, r, http.StatusNotFound, notFoundMsg)
	case errors.Is(err, build.ErrNotFound):
		writeError(rw, r, http.StatusNotFound, msgBuildNotFound)
	default:
		writeInternalError(rw, r, err)
	}
}

func idFromPath(r *http.Request) (uuid.UUID, error) {
	return uuid.Parse(r.PathValue("id"))
}
