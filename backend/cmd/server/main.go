package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"payup/internal/domain"
	"payup/internal/store"
)

type createGroupRequest struct {
	Name        string   `json:"name"`
	Currency    string   `json:"currency"`
	OwnerName   string   `json:"ownerName"`
	MemberNames []string `json:"memberNames"`
}

type createExpenseRequest struct {
	Description    string        `json:"description"`
	AmountMinor    int64         `json:"amountMinor"`
	ExpenseDate    string        `json:"expenseDate"`
	CreatedBy      string        `json:"createdBy"`
	Payers         []store.Payer `json:"payers"`
	ParticipantIDs []string      `json:"participantIds"`
}

type createSettlementRequest struct {
	FromMemberID string `json:"fromMemberId"`
	ToMemberID   string `json:"toMemberId"`
	MinorUnits   int64  `json:"minorUnits"`
}

func id(prefix string) string {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return prefix + "-" + hex.EncodeToString([]byte(time.Now().Format("150405.000000")))
	}
	return prefix + "-" + hex.EncodeToString(raw[:])
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func main() {
	ctx := context.Background()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://postgres:postgres@localhost:5432/payup?sslmode=disable"
	}

	s, err := store.New(ctx, databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()

	migration, err := os.ReadFile("migrations/001_init.sql")
	if err != nil {
		log.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, string(migration)); err != nil {
		log.Fatal(err)
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	allowedOrigins := strings.Fields(os.Getenv("ALLOWED_ORIGINS"))
	if len(allowedOrigins) == 0 {
		allowedOrigins = []string{"http://localhost:5173", "http://127.0.0.1:5173"}
	}
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	})
	r.Get("/ready", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Pool.Ping(r.Context()); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"status": "not_ready"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/groups", func(w http.ResponseWriter, r *http.Request) {
			groups, err := s.ListGroups(r.Context())
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, groups)
		})
		r.Post("/groups", func(w http.ResponseWriter, r *http.Request) {
			var request createGroupRequest
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
				return
			}
			groupID := id("group")
			ownerID := id("member")
			group, err := s.CreateGroup(r.Context(), groupID, request.Name, request.Currency, ownerID, request.OwnerName, request.MemberNames)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusCreated, group)
		})
		r.Post("/groups/{groupID}/expenses", func(w http.ResponseWriter, r *http.Request) {
			groupID := chi.URLParam(r, "groupID")
			var request createExpenseRequest
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
				return
			}
			if request.ExpenseDate == "" {
				request.ExpenseDate = time.Now().Format(time.DateOnly)
			}
			expense, err := s.CreateExpense(
				r.Context(), id("expense"), groupID, request.Description, request.ExpenseDate,
				request.CreatedBy, request.AmountMinor, request.Payers, request.ParticipantIDs,
			)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusCreated, expense)
		})
		r.Get("/groups/{groupID}/expenses", func(w http.ResponseWriter, r *http.Request) {
			expenses, err := s.ListExpenses(r.Context(), chi.URLParam(r, "groupID"))
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, expenses)
		})
		r.Get("/groups/{groupID}/balances", func(w http.ResponseWriter, r *http.Request) {
			balances, err := s.Balances(r.Context(), chi.URLParam(r, "groupID"))
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, balances)
		})
		r.Get("/groups/{groupID}/reimbursements", func(w http.ResponseWriter, r *http.Request) {
			balances, err := s.Balances(r.Context(), chi.URLParam(r, "groupID"))
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			plan := domain.ReimbursementPlan(balances)
			writeJSON(w, http.StatusOK, plan)
		})
		r.Post("/groups/{groupID}/settlements", func(w http.ResponseWriter, r *http.Request) {
			var request createSettlementRequest
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
				return
			}
			err := s.CreateSettlement(
				r.Context(), id("settlement"), chi.URLParam(r, "groupID"),
				request.FromMemberID, request.ToMemberID, request.MinorUnits,
			)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusCreated, map[string]string{"status": "recorded"})
		})
	})

	addr := ":" + os.Getenv("PORT")
	if os.Getenv("PORT") == "" {
		addr = ":8080"
	}
	log.Printf("PayUp API listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, r))
}
