package server

import (
	"errors"
	"net/http"
	"strconv"
)

// maxRequestBodyBytes caps a POST body. Without a cap, json.Decode reads
// whatever arrives and the handlers then allocate on the decoded length, so
// one request can take the process to its memory limit -- and on a public
// server nobody has to log in to send it.
//
// 32 MB is far above real traffic: the annotation pipeline posts 600 variants
// a chunk, which is tens of kilobytes. It is low enough that a body reaching
// it is a mistake or an attack rather than a client doing its job.
const maxRequestBodyBytes = 32 << 20

// maxBatchItems caps how many entries one POST may carry. The body limit
// alone does not: a megabyte of short HGVS strings is tens of thousands of
// annotations, each walking every overlapping transcript.
//
// Set well above anything a real client sends -- the pipeline's default chunk
// is 600 -- so this rejects abuse without changing what a mirror answers.
const maxBatchItems = 10000

// limitRequestBody caps every request body. Doing it here rather than in each
// handler is what keeps it true of handlers added later: there are eleven
// decode sites today and the next one would have been unprotected.
func limitRequestBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}

// bodyTooLarge reports whether a decode failed because the body hit the cap,
// so the handler can answer 413 instead of calling it malformed JSON. A
// client that sent too much should be told that, not told its syntax is
// wrong.
func bodyTooLarge(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

// writeDecodeError turns a body-decode failure into the right status.
func writeDecodeError(w http.ResponseWriter, err error) {
	if bodyTooLarge(err) {
		writeError(w, http.StatusRequestEntityTooLarge,
			"request body too large")
		return
	}
	writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
}

// tooManyItems reports a batch that exceeds the cap, and says what the cap is
// so a client can chunk to it rather than guess.
func tooManyItems(w http.ResponseWriter, n int) bool {
	if n <= maxBatchItems {
		return false
	}
	writeError(w, http.StatusBadRequest,
		"too many items in one request: send at most "+strconv.Itoa(maxBatchItems)+
			", got "+strconv.Itoa(n))
	return true
}
