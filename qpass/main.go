package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	address := os.Getenv("HTTP_ADDR")
	if address == "" {
		address = "127.0.0.1:8080"
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	db, err := pgxpool.New(startup, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Ping(startup); err != nil {
		return err
	}

	server := &http.Server{
		Addr: address, Handler: routes(store{db}), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	log.Printf("qpass listening on %s", address)
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func routes(s store) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.db.Ping(r.Context()); err != nil {
			problem(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /tickets", func(w http.ResponseWriter, r *http.Request) {
		var input createTicket
		if !readJSON(w, r, &input) {
			return
		}
		if !uuidPattern.MatchString(input.BranchID) || !uuidPattern.MatchString(input.ServiceID) ||
			!uuidPattern.MatchString(input.RequestID) || !validDate(input.BusinessDate) ||
			strings.TrimSpace(input.TicketNumber) == "" || utf8.RuneCountInString(input.TicketNumber) > 20 ||
			strings.ContainsRune(input.TicketNumber, 0) {
			problem(w, http.StatusBadRequest, "provide valid branch_id, service_id, request_id, business_date and ticket_number")
			return
		}
		input.BranchID = strings.ToLower(input.BranchID)
		input.ServiceID = strings.ToLower(input.ServiceID)
		input.RequestID = strings.ToLower(input.RequestID)
		ticket, created, err := s.create(r.Context(), input)
		if err != nil {
			storeError(w, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
			var resource struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(ticket, &resource) == nil {
				w.Header().Set("Location", "/tickets/"+resource.ID)
			}
		}
		writeJSON(w, status, ticket)
	})
	mux.HandleFunc("GET /tickets", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		branch, service, date, status := query.Get("branch_id"), query.Get("service_id"), query.Get("business_date"), query.Get("status")
		if !uuidPattern.MatchString(branch) || !uuidPattern.MatchString(service) || !validDate(date) || !validStatus(status) {
			problem(w, http.StatusBadRequest, "provide valid branch_id, service_id and business_date and an optional ticket status")
			return
		}
		limit, offset, ok := pagination(w, r)
		if !ok {
			return
		}
		tickets, err := s.list(r.Context(), branch, service, date, status, limit, offset)
		respond(w, tickets, err)
	})
	mux.HandleFunc("GET /tickets/{id}", withTicketID(func(w http.ResponseWriter, r *http.Request, id string) {
		ticket, err := s.get(r.Context(), id)
		respond(w, ticket, err)
	}))
	mux.HandleFunc("GET /tickets/{id}/events", withTicketID(func(w http.ResponseWriter, r *http.Request, id string) {
		limit, offset, ok := pagination(w, r)
		if !ok {
			return
		}
		if _, err := s.get(r.Context(), id); err != nil {
			storeError(w, err)
			return
		}
		events, err := s.events(r.Context(), id, limit, offset)
		respond(w, events, err)
	}))
	mux.HandleFunc("POST /tickets/{id}/events", withTicketID(func(w http.ResponseWriter, r *http.Request, id string) {
		var action ticketAction
		if !readJSON(w, r, &action) {
			return
		}
		if status, _ := nextStatus("", action.EventType); status == "" {
			problem(w, http.StatusBadRequest, "invalid event_type")
			return
		}
		if (action.EventType == "TRANSFERRED") != (action.ServiceID != nil) {
			problem(w, http.StatusBadRequest, "service_id is required for TRANSFERRED and only valid for that event")
			return
		}
		for _, value := range []*string{action.CounterID, action.UserID, action.ServiceID} {
			if value != nil {
				if !uuidPattern.MatchString(*value) {
					problem(w, http.StatusBadRequest, "counter_id, user_id and service_id must be UUIDs when supplied")
					return
				}
				*value = strings.ToLower(*value)
			}
		}
		var metadata map[string]json.RawMessage
		if len(action.Metadata) > 0 && json.Unmarshal(action.Metadata, &metadata) != nil {
			problem(w, http.StatusBadRequest, "metadata must be an object or null")
			return
		}
		ticket, err := s.act(r.Context(), id, action)
		respond(w, ticket, err)
	}))
	return http.TimeoutHandler(mux, 10*time.Second, "request timed out")
}

func withTicketID(handler func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !uuidPattern.MatchString(id) {
			problem(w, http.StatusBadRequest, "invalid ticket id")
			return
		}
		handler(w, r, id)
	}
}

func validDate(value string) bool {
	date, err := time.Parse(time.DateOnly, value)
	return err == nil && date.Year() > 0 && date.Format(time.DateOnly) == value
}

func validStatus(value string) bool {
	switch value {
	case "", "WAITING", "CALLED", "SERVING", "COMPLETED", "SKIPPED", "CANCELLED":
		return true
	default:
		return false
	}
}

func pagination(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	query := r.URL.Query()
	limit, offset := 50, 0
	var limitErr, offsetErr error
	if value := query.Get("limit"); value != "" {
		limit, limitErr = strconv.Atoi(value)
	}
	if value := query.Get("offset"); value != "" {
		offset, offsetErr = strconv.Atoi(value)
	}
	if limitErr != nil || offsetErr != nil || limit < 1 || limit > 100 || offset < 0 || offset > 2147483647 {
		problem(w, http.StatusBadRequest, "limit must be 1–100 and offset must be 0–2147483647")
		return 0, 0, false
	}
	return limit, offset, true
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(dst)
	if err == nil {
		err = decoder.Decode(new(any))
		if errors.Is(err, io.EOF) {
			return true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		problem(w, http.StatusRequestEntityTooLarge, "request body exceeds 64 KiB")
	} else {
		problem(w, http.StatusBadRequest, "expected a single JSON object with valid fields")
	}
	return false
}

func respond(w http.ResponseWriter, value any, err error) {
	if err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func storeError(w http.ResponseWriter, err error) {
	var dbError *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		problem(w, http.StatusNotFound, "ticket not found")
	case errors.Is(err, errConflict):
		problem(w, http.StatusConflict, err.Error())
	case errors.As(err, &dbError) && dbError.Code == "23505":
		problem(w, http.StatusConflict, "ticket number already exists for this branch and business date")
	case dbError != nil && dbError.Code == "23503":
		problem(w, http.StatusUnprocessableEntity, "a referenced branch, service, counter or user does not exist")
	case dbError != nil && strings.HasPrefix(dbError.Code, "22"):
		problem(w, http.StatusBadRequest, "invalid data value")
	default:
		log.Printf("database operation failed: %v", err)
		problem(w, http.StatusInternalServerError, "internal server error")
	}
}

func problem(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write response: %v", err)
	}
}
