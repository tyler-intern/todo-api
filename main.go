package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var pool *pgxpool.Pool

type todo struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Completed   bool       `json:"completed"`
	Hierarchy   int        `json:"hierarchy"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   *time.Time `json:"updated_at,omitempty"`
	Description *string    `json:"description,omitempty"`
	Notes       *string    `json:"notes,omitempty"`
	DueDate     *time.Time `json:"due_date,omitempty"`
}
type createTodoReq struct {
	Title       string     `json:"title"`
	Description *string    `json:"description,omitempty"`
	DueDate     *time.Time `json:"due_date,omitempty"`
}
type patchTodoReq struct {
	Title       *string    `json:"title"`
	Completed   *bool      `json:"completed"`
	Description *string    `json:"description,omitempty"`
	Notes       *string    `json:"notes,omitempty"`
	DueDate     *time.Time `json:"due_date,omitempty"`
}
type reorderReq struct {
	IDs []string `json:"ids"`
}

func todoItemHandler(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/todos/")
	id = strings.Trim(id, "/")
	if id == "" {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
		return
	}
	switch r.Method {
	//Get one todo
	case http.MethodGet:
		ctx := r.Context()
		var t todo
		err := pool.QueryRow(ctx, `
			SELECT id, title, completed, hierarchy, created_at, updated_at, description, notes, due_date
			FROM todos
			WHERE id = $1
		`, id).Scan(&t.ID, &t.Title, &t.Completed, &t.Hierarchy, &t.CreatedAt, &t.UpdatedAt, &t.Description, &t.Notes, &t.DueDate)
		if err != nil {
			if err == pgx.ErrNoRows {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			log.Printf("get todo: %v", err)
			http.Error(w, `{"error":"database query failed"}`, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(t); err != nil {
			log.Printf("encode todo: %v", err)
		}
		return
	//Delete one todo
	case http.MethodDelete:
		ctx := r.Context()

		cmd, err := pool.Exec(ctx, `DELETE FROM todos WHERE id = $1`, id)
		if err != nil {
			log.Printf("delete todo: %v", err)
			http.Error(w, `{"error":"database delete failed"}`, http.StatusInternalServerError)
			return
		}

		if cmd.RowsAffected() == 0 {
			http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
			return
		}

		w.WriteHeader(http.StatusNoContent) // 204
		return
	//Update one todo
	case http.MethodPatch:
		ctx := r.Context()
		dec := json.NewDecoder(r.Body)
		var req patchTodoReq
		if err := dec.Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
			return
		}
		// Build the query dynamically
		var setClauses []string
		var args []any
		argID := 1
		if req.Title != nil {
			setClauses = append(setClauses, fmt.Sprintf("title = $%d", argID))
			args = append(args, *req.Title)
			argID++
		}
		if req.Completed != nil {
			setClauses = append(setClauses, fmt.Sprintf("completed = $%d", argID))
			args = append(args, *req.Completed)
			argID++
		}
		if req.Description != nil {
			setClauses = append(setClauses, fmt.Sprintf("description = $%d", argID))
			args = append(args, req.Description)
			argID++
		}
		if req.Notes != nil {
			setClauses = append(setClauses, fmt.Sprintf("notes = $%d", argID))
			args = append(args, req.Notes)
			argID++
		}
		if req.DueDate != nil {
			setClauses = append(setClauses, fmt.Sprintf("due_date = $%d", argID))
			args = append(args, req.DueDate)
			argID++
		}
		//error handling
		if len(setClauses) == 0 {
			http.Error(w, `{"error":"no fields to update"}`, http.StatusBadRequest)
			return
		}
		// Always update updated_at
		setClauses = append(setClauses, "updated_at = NOW()")

		query := fmt.Sprintf(`
			UPDATE todos SET %s WHERE id = $%d 
			RETURNING id, title, completed, hierarchy, created_at, updated_at, description, notes, due_date
		`, strings.Join(setClauses, ", "), argID)

		args = append(args, id) // Add the ID as the final argument

		var t todo
		err := pool.QueryRow(ctx, query, args...).Scan(
			&t.ID, &t.Title, &t.Completed, &t.Hierarchy, &t.CreatedAt, &t.UpdatedAt, &t.Description, &t.Notes, &t.DueDate,
		)

		if err != nil {
			log.Printf("patch todo: %v", err)
			http.Error(w, `{"error":"update failed"}`, 500)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(t)
		return

	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
}

// BULK implementation, going to add a drag and drop hierarchy feature.
func reorderHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	// Declare and decode 'req' right here
	var req reorderReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	tx, err := pool.Begin(ctx)
	if err != nil {
		log.Printf("begin tx: %v", err)
		http.Error(w, `{"error":"database error"}`, 500)
		return
	}
	defer tx.Rollback(ctx)

	// Now 'req' is defined and can be used in your loops
	for i, id := range req.IDs {
		_, err := tx.Exec(ctx, "UPDATE todos SET hierarchy = $1 WHERE id = $2", -(i + 1), id)
		if err != nil {
			log.Printf("temp update: %v", err)
			return
		}
	}

	for i, id := range req.IDs {
		_, err := tx.Exec(ctx, "UPDATE todos SET hierarchy = $1 WHERE id = $2", i, id)
		if err != nil {
			log.Printf("final update: %v", err)
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		log.Printf("commit: %v", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// CORS implementation
func enableCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Allow your Next.js dev server
		w.Header().Set("Access-Control-Allow-Origin", "http://localhost:3000")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, PUT, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		// Handle the "preflight" request
		if r.Method == "OPTIONS" {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// Minimal dev server so `go run .` works before you add routes + DB.
func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3001"
	}

	// 1. Database Setup
	ctx := context.Background()
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL is not set (did you `source .env`?)")
	}
	var err error
	pool, err = pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	// 2. Create the Mux
	mux := http.NewServeMux()

	// 3. Register Routes to the MUX
	// Handling Get all and Post todos
	mux.HandleFunc("/todos", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			dec := json.NewDecoder(r.Body)
			var req createTodoReq
			if err := dec.Decode(&req); err != nil {
				http.Error(w, `{"error":"invalid JSON"}`, http.StatusBadRequest)
				return
			}
			title := strings.TrimSpace(req.Title)
			if title == "" {
				http.Error(w, `{"error":"title is required"}`, http.StatusBadRequest)
				return
			}
			var t todo
			err := pool.QueryRow(r.Context(), `
				INSERT INTO todos (title, description, due_date, hierarchy)
				VALUES ($1, $2, $3, (SELECT COALESCE(MAX(hierarchy), -1) + 1 FROM todos))
				RETURNING id, title, completed, hierarchy, created_at, updated_at, description, notes, due_date
			`, title, req.Description, req.DueDate).Scan(
				&t.ID, &t.Title, &t.Completed, &t.Hierarchy, &t.CreatedAt, &t.UpdatedAt, &t.Description, &t.Notes, &t.DueDate)
			if err != nil {
				log.Printf("insert todo: %v", err)
				http.Error(w, `{"error":"database insert failed"}`, http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(t)

		case http.MethodGet:
			rows, err := pool.Query(r.Context(), `SELECT id, title, completed, hierarchy, created_at, updated_at, description, notes, due_date
			FROM todos 
			ORDER BY hierarchy ASC`)
			if err != nil {
				http.Error(w, `{"error":"query failed"}`, 500)
				return
			}
			defer rows.Close()
			todos := []todo{}
			for rows.Next() {
				var t todo
				rows.Scan(&t.ID, &t.Title, &t.Completed, &t.Hierarchy, &t.CreatedAt, &t.UpdatedAt, &t.Description, &t.Notes, &t.DueDate)
				todos = append(todos, t)
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(todos)
		default:
			http.Error(w, `{"error":"method not allowed"}`, 405)
		}
	})

	// Individual item handler (GET /todos/id, PATCH, DELETE)
	mux.HandleFunc("/todos/", todoItemHandler)
	// BULK reorder handler
	mux.HandleFunc("/todos/reorder", reorderHandler)

	// Health check
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"ok": true})
	})

	// 4. Wrap everything in CORS
	handler := enableCORS(mux)

	// 5. START THE SERVER (Only one call here!)
	fmt.Printf("API listening on http://localhost:%s\n", port)
	log.Fatal(http.ListenAndServe(":"+port, handler))
}
