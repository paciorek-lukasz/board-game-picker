package httpapi

import (
	"encoding/json"
	"net/http"
)

// Problem is an error answer in the format of RFC 9457 (application/problem+json).
type Problem struct {
	Title  string       `json:"title"`
	Status int          `json:"status"`
	Detail string       `json:"detail,omitempty"`
	Reason string       `json:"reason,omitempty"` // for programs: why a service refused, e.g. NOT_ENOUGH_RATINGS
	Errors []FieldError `json:"errors,omitempty"` // the fields of the request that are wrong
}

// FieldError says what is wrong with one field of a request.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// newProblem builds a problem titled with the standard text of the status.
func newProblem(status int, detail string) Problem {
	return Problem{Title: http.StatusText(status), Status: status, Detail: detail}
}

// invalidFieldsProblem is the 400 answer that lists what is wrong with the fields of a request.
func invalidFieldsProblem(fieldErrors ...FieldError) Problem {
	problem := newProblem(http.StatusBadRequest, "the request has invalid fields")
	problem.Errors = fieldErrors
	return problem
}

func writeProblem(writer http.ResponseWriter, problem Problem) {
	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(problem.Status)
	// the status is already sent, so a failure to write (the client left) cannot be answered
	_ = json.NewEncoder(writer).Encode(problem)
}
