package controller

import (
	"net/http"
	"strings"
)

// ErrorResponse стандартизированный формат для возврата ошибок API.
// @Description Тело любой ошибки API. Поле code совпадает с HTTP-статусом ответа.
type ErrorResponse struct {
	// HTTP статус код
	Code int `json:"code" example:"400"`
	// Человекочитаемое сообщение
	Message string `json:"message" example:"Bad request"`
} // @name ErrorResponse

func mergeMsgs(message string, msgs []string) string {
	if len(msgs) > 0 {
		message += ": " + strings.Join(msgs, ": ")
	}
	return message
}

func InternalError(w http.ResponseWriter, msgs ...string) {
	message := mergeMsgs("Internal server error", msgs)
	WriteJSON(
		w,
		ErrorResponse{Code: http.StatusInternalServerError, Message: message},
		http.StatusInternalServerError,
	)
}

func Unauthorized(w http.ResponseWriter, msgs ...string) {
	message := mergeMsgs("Unauthorized", msgs)
	WriteJSON(
		w,
		ErrorResponse{Code: http.StatusUnauthorized, Message: message},
		http.StatusUnauthorized,
	)
}

func Forbidden(w http.ResponseWriter, msgs ...string) {
	message := mergeMsgs("Forbidden", msgs)
	WriteJSON(
		w,
		ErrorResponse{Code: http.StatusForbidden, Message: message},
		http.StatusForbidden,
	)
}

func BadRequest(w http.ResponseWriter, msgs ...string) {
	message := mergeMsgs("Bad request", msgs)
	WriteJSON(
		w,
		ErrorResponse{Code: http.StatusBadRequest, Message: message},
		http.StatusBadRequest,
	)
}

func AlreadyExists(w http.ResponseWriter, msgs ...string) {
	message := mergeMsgs("Conflict", msgs)
	WriteJSON(
		w,
		ErrorResponse{Code: http.StatusConflict, Message: message},
		http.StatusConflict,
	)
}

func Gone(w http.ResponseWriter, msgs ...string) {
	message := mergeMsgs("Gone", msgs)
	WriteJSON(
		w,
		ErrorResponse{Code: http.StatusGone, Message: message},
		http.StatusGone,
	)
}

func NotFound(w http.ResponseWriter, msgs ...string) {
	message := mergeMsgs("Not found", msgs)
	WriteJSON(
		w,
		ErrorResponse{Code: http.StatusNotFound, Message: message},
		http.StatusNotFound,
	)
}

func ServiceUnavailable(w http.ResponseWriter, msgs ...string) {
	message := mergeMsgs("Service unavailable", msgs)
	WriteJSON(
		w,
		ErrorResponse{Code: http.StatusServiceUnavailable, Message: message},
		http.StatusServiceUnavailable,
	)
}
