package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"
)

// maxBodyBytes is the largest body the gateway reads. The longest text a client may send is 1000
// characters (a bio, a note), which is 4 KB in UTF-8, so 16 KiB leaves room and keeps one request
// from holding much memory.
const maxBodyBytes = 16 << 10

// decodeJSONBody reads the body of the request into target. It insists on a JSON object and
// refuses what it does not know: a field that is not in target, a field of the wrong type, data
// after the object. When it refuses, it answers itself and returns false.
func decodeJSONBody(writer http.ResponseWriter, request *http.Request, target any) (ok bool) {
	if mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		writeProblem(writer, newProblem(http.StatusUnsupportedMediaType, "the Content-Type must be application/json"))
		return false
	}

	body, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, maxBodyBytes))
	if err != nil {
		writeProblem(writer, problemOfBodyError(err))
		return false
	}
	// the JSON decoder would replace a broken byte with U+FFFD, a silent change of what was sent
	if !utf8.Valid(body) {
		writeProblem(writer, newProblem(http.StatusBadRequest, "the body must be valid UTF-8 text"))
		return false
	}
	// "null" and the like would decode without an error and leave target empty
	if trimmed := bytes.TrimSpace(body); len(trimmed) == 0 {
		writeProblem(writer, newProblem(http.StatusBadRequest, "the body is empty"))
		return false
	} else if trimmed[0] != '{' {
		writeProblem(writer, newProblem(http.StatusBadRequest, "the body must be a JSON object"))
		return false
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeProblem(writer, problemOfBodyError(err))
		return false
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		writeProblem(writer, newProblem(http.StatusBadRequest, "the body must hold one JSON object and nothing else"))
		return false
	}
	return true
}

func problemOfBodyError(err error) Problem {
	var tooBig *http.MaxBytesError
	var wrongType *json.UnmarshalTypeError
	switch {
	case errors.As(err, &tooBig):
		return newProblem(http.StatusRequestEntityTooLarge, fmt.Sprintf("the body is over %d KiB", maxBodyBytes>>10))
	case errors.As(err, &wrongType) && wrongType.Field != "":
		return invalidFieldsProblem(FieldError{Field: wrongType.Field, Message: "has the wrong type, want " + typeNameInJSON(wrongType.Type.String())})
	// the decoder has no typed error for an unknown field, only this text
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		unknownName := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
		return invalidFieldsProblem(FieldError{Field: unknownName, Message: "unknown field"})
	default:
		return newProblem(http.StatusBadRequest, "the body is not valid JSON")
	}
}

// typeNameInJSON names a Go type the way JSON does.
func typeNameInJSON(goType string) string {
	switch {
	case strings.HasPrefix(goType, "int"), strings.HasPrefix(goType, "float"), strings.HasPrefix(goType, "uint"):
		return "a number"
	case goType == "bool":
		return "true or false"
	default:
		return "text"
	}
}
