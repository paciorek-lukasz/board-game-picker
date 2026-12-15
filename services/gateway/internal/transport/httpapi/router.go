package httpapi

import "net/http"

// answerUnmatchedWithProblem serves the routes and answers as a problem what none of them
// matches; on its own http.ServeMux would answer that in plain text.
func answerUnmatchedWithProblem(routes *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		muxHandler, pattern := routes.Handler(request)
		if pattern != "" {
			routes.ServeHTTP(writer, request) // ServeHTTP, not muxHandler: it sets the path values
			return
		}

		// no route: let the mux decide between 404 and 405, and keep its status and Allow header
		unmatchedResponse := &statusOnlyWriter{header: http.Header{}}
		muxHandler.ServeHTTP(unmatchedResponse, request)
		if unmatchedResponse.status < http.StatusBadRequest {
			routes.ServeHTTP(writer, request) // a redirect to the clean path, not an error
			return
		}
		if allowedMethods := unmatchedResponse.header.Get("Allow"); allowedMethods != "" {
			writer.Header().Set("Allow", allowedMethods)
		}
		writeProblem(writer, newProblem(unmatchedResponse.status, ""))
	})
}

// statusOnlyWriter keeps the status and headers of an answer and drops its body.
type statusOnlyWriter struct {
	header http.Header
	status int
}

func (writer *statusOnlyWriter) Header() http.Header            { return writer.header }
func (writer *statusOnlyWriter) WriteHeader(status int)         { writer.status = status }
func (writer *statusOnlyWriter) Write(body []byte) (int, error) { return len(body), nil }
