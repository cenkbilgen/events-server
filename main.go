package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"zombiezen.com/go/sqlite"
	"zombiezen.com/go/sqlite/sqlitex"
)

type Event struct {
	ID          int       `json:"id"`
	Title       string    `json:"title"`
	Location    string    `json:"location"`
	Description string    `json:"description"`
	StartTime   time.Time `json:"start_time"`
	EndTime     time.Time `json:"end_time"`
	Attendees   int       `json:"attendees"`
}

var conn *sqlite.Conn

func main() {
	var err error
	conn, err = sqlite.OpenConn("events.db")
	if err != nil {
		log.Fatal("open sqlite:", err)
	}
	defer conn.Close()

	createTable()

	http.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{"message": "Local Events API running"})
	})

	http.HandleFunc("/events/add", addEventHandler)
	http.HandleFunc("/events/list", listEventsHandler)
	http.HandleFunc("/events/", getEventByIDHandler)

	log.Println("✅ Server running at http://127.0.0.1:8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func createTable() {
	sql := `
	CREATE TABLE IF NOT EXISTS events (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		location TEXT,
		description TEXT,
		start_time TEXT,
		end_time TEXT,
		attendees INTEGER
	);`
	if err := sqlitex.Execute(conn, sql, nil); err != nil {
		log.Fatal("create table:", err)
	}
}

// ---------------------------------------------------------
// POST /events/add
// ---------------------------------------------------------
func addEventHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var e Event
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if e.StartTime.IsZero() {
		e.StartTime = time.Now()
	}
	if e.EndTime.IsZero() {
		e.EndTime = e.StartTime.Add(2 * time.Hour)
	}

	err := sqlitex.ExecuteTransient(conn,
		`INSERT INTO events (title, location, description, start_time, end_time, attendees)
		 VALUES (?, ?, ?, ?, ?, ?);`,
		&sqlitex.ExecOptions{
			Args: []any{
				e.Title, e.Location, e.Description,
				e.StartTime.Format(time.RFC3339),
				e.EndTime.Format(time.RFC3339),
				e.Attendees,
			},
		})
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	e.ID = int(conn.LastInsertRowID())
	w.WriteHeader(http.StatusCreated)
	writeJSON(w, e)
}

// ---------------------------------------------------------
// GET /events/list
// ---------------------------------------------------------
func listEventsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var ids []int
	err := sqlitex.Execute(conn,
		`SELECT id FROM events ORDER BY id;`,
		&sqlitex.ExecOptions{
			ResultFunc: func(stmt *sqlite.Stmt) error {
				ids = append(ids, int(stmt.ColumnInt64(0)))
				return nil
			},
		})
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	writeJSON(w, ids)
}

// ---------------------------------------------------------
// GET /events/{id}
// ---------------------------------------------------------
func getEventByIDHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/events/")
	if path == "" {
		http.NotFound(w, r)
		return
	}

	id, err := strconv.Atoi(path)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}

	var e Event
	err = sqlitex.Execute(conn,
		`SELECT id, title, location, description, start_time, end_time, attendees
		 FROM events WHERE id = ?;`,
		&sqlitex.ExecOptions{
			Args: []any{id},
			ResultFunc: func(stmt *sqlite.Stmt) error {
				e.ID = int(stmt.ColumnInt64(0))
				e.Title = stmt.ColumnText(1)
				e.Location = stmt.ColumnText(2)
				e.Description = stmt.ColumnText(3)
				start := stmt.ColumnText(4)
				end := stmt.ColumnText(5)
				e.StartTime, _ = time.Parse(time.RFC3339, start)
				e.EndTime, _ = time.Parse(time.RFC3339, end)
				e.Attendees = int(stmt.ColumnInt64(6))
				return nil
			},
		})
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	if e.ID == 0 {
		http.Error(w, "event not found", http.StatusNotFound)
		return
	}

	writeJSON(w, e)
}
