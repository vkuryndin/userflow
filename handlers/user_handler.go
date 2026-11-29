package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/vkuryndin/userflow/metrics"
	"github.com/vkuryndin/userflow/models"
	"github.com/vkuryndin/userflow/services"
	"github.com/vkuryndin/userflow/utils"
	"golang.org/x/time/rate"
)

type UserHandler struct {
	users  *services.UserService
	events utils.Publisher
	logger *slog.Logger
}

func NewRouter(users *services.UserService, events utils.Publisher, m *metrics.Metrics, limiter *rate.Limiter, logger *slog.Logger) http.Handler {
	h := &UserHandler{users: users, events: events, logger: logger}
	router := mux.NewRouter()
	limited := utils.RateLimitMiddleware(limiter, func(w http.ResponseWriter, r *http.Request) {
		// Rate-limit rejections are recorded by metrics, not enqueued for each request.
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusTooManyRequests)
		if _, err := io.WriteString(w, "{\"error\":\"too many requests\"}\n"); err != nil {
			h.logger.Warn("write response", "error", err)
		}
	})
	register := func(path, method string, handler http.HandlerFunc) {
		wrapped := m.WrapMethod(path, method, limited(handler))
		if path == "/api/users" {
			// Static routes need no regular expression or path variables.
			exactPath(router, path).Handler(wrapped).Methods(method)
			return
		}
		router.Handle(path, wrapped).Methods(method)
	}
	register("/api/users", http.MethodGet, h.list)
	register("/api/users", http.MethodPost, h.create)
	register("/api/users/{id}", http.MethodGet, h.get)
	register("/api/users/{id}", http.MethodPut, h.update)
	register("/api/users/{id}", http.MethodDelete, h.delete)
	exactPath(router, "/healthz").HandlerFunc(health).Methods(http.MethodGet)
	exactPath(router, "/metrics").Handler(m.Handler()).Methods(http.MethodGet)
	router.NotFoundHandler = m.Wrap("unmatched", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.fail(w, http.StatusNotFound, "route not found") }))
	router.MethodNotAllowedHandler = m.Wrap("unmatched", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.fail(w, http.StatusMethodNotAllowed, "method not allowed")
	}))
	return newStaticDispatcher(router)
}

// exactPath uses Gorilla Mux's normal dispatch, path cleaning and method
// matching, without compiling or evaluating a regular expression for a literal.
func exactPath(router *mux.Router, path string) *mux.Route {
	return router.MatcherFunc(func(r *http.Request, _ *mux.RouteMatch) bool {
		return r.URL.Path == path
	})
}

type errorResponse struct {
	Error string `json:"error"`
}

func (h *UserHandler) write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		h.logger.Warn("write response", "error", err)
	}
}

func (h *UserHandler) fail(w http.ResponseWriter, status int, message string) {
	h.events.Publish(utils.Event{Action: "ERROR", Status: status, Message: message})
	h.write(w, status, errorResponse{Error: message})
}

func (h *UserHandler) id(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(mux.Vars(r)["id"])
	if err != nil || id <= 0 {
		h.fail(w, http.StatusBadRequest, "id must be a positive integer")
		return 0, false
	}
	return id, true
}

func (h *UserHandler) input(w http.ResponseWriter, r *http.Request) (models.UserInput, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input *models.UserInput
	if err := decoder.Decode(&input); err != nil {
		h.decodeError(w, err)
		return models.UserInput{}, false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		h.decodeError(w, err)
		return models.UserInput{}, false
	}
	if input == nil {
		h.fail(w, http.StatusBadRequest, "expected a JSON object")
		return models.UserInput{}, false
	}
	validated, err := input.Validate()
	if err != nil {
		h.fail(w, http.StatusBadRequest, err.Error())
		return models.UserInput{}, false
	}
	return validated, true
}

func (h *UserHandler) decodeError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		h.fail(w, http.StatusRequestEntityTooLarge, "request body exceeds 16 KiB")
		return
	}
	h.fail(w, http.StatusBadRequest, "invalid JSON body")
}

func (h *UserHandler) list(w http.ResponseWriter, r *http.Request) {
	body, err := h.users.ListJSON()
	if err != nil {
		h.fail(w, http.StatusInternalServerError, "could not encode users")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, body); err != nil {
		h.logger.Warn("write response", "error", err)
	}
}
func (h *UserHandler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	user, found := h.users.Get(id)
	if !found {
		h.fail(w, http.StatusNotFound, "user not found")
		return
	}
	h.write(w, http.StatusOK, user)
}
func (h *UserHandler) create(w http.ResponseWriter, r *http.Request) {
	input, ok := h.input(w, r)
	if !ok {
		return
	}
	user := h.users.Create(input)
	h.events.Publish(utils.Event{Action: "CREATE", UserID: user.ID})
	w.Header().Set("Location", "/api/users/"+strconv.Itoa(user.ID))
	h.write(w, http.StatusCreated, user)
}
func (h *UserHandler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	input, ok := h.input(w, r)
	if !ok {
		return
	}
	user, found := h.users.Update(id, input)
	if !found {
		h.fail(w, http.StatusNotFound, "user not found")
		return
	}
	h.events.Publish(utils.Event{Action: "UPDATE", UserID: id})
	h.write(w, http.StatusOK, user)
}
func (h *UserHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := h.id(w, r)
	if !ok {
		return
	}
	if !h.users.Delete(id) {
		h.fail(w, http.StatusNotFound, "user not found")
		return
	}
	h.events.Publish(utils.Event{Action: "DELETE", UserID: id})
	w.WriteHeader(http.StatusNoContent)
}
