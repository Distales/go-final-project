// Package api implements the JSON endpoints used by the supplied web client.
package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Distales/go-final-project/pkg/db"
	"github.com/Distales/go-final-project/pkg/schedule"
)

type Server struct {
	store *db.Store
	auth  *Auth
}

func New(store *db.Store, password, webDir string) (http.Handler, error) {
	auth, err := NewAuth(password)
	if err != nil {
		return nil, err
	}
	s := &Server{store: store, auth: auth}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/nextdate", s.nextDate)
	mux.HandleFunc("/api/task", auth.Require(s.task))
	mux.HandleFunc("/api/tasks", auth.Require(s.tasks))
	mux.HandleFunc("/api/task/done", auth.Require(s.done))
	mux.HandleFunc("/api/signin", auth.SignIn)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusNotFound, "Неизвестный API-запрос")
	})
	mux.Handle("/", http.FileServer(http.Dir(webDir)))
	return mux, nil
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("write response: %v", err)
	}
}

func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func method(w http.ResponseWriter, r *http.Request, want string) bool {
	if r.Method == want {
		return true
	}
	w.Header().Set("Allow", want)
	fail(w, http.StatusMethodNotAllowed, "Метод не поддерживается")
	return false
}

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(v); err != nil {
		return fmt.Errorf("некорректный JSON: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("запрос должен содержать один JSON-объект")
	}
	return nil
}

func validID(id string) bool { n, err := strconv.ParseInt(id, 10, 64); return err == nil && n > 0 }

func checkTask(t *db.Task, now time.Time) error {
	if strings.TrimSpace(t.Title) == "" {
		return fmt.Errorf("не указан заголовок задачи")
	}
	if t.Date == "" {
		t.Date = now.Format(schedule.DateFormat)
	}
	_, err := time.Parse(schedule.DateFormat, t.Date)
	if err != nil || len(t.Date) != 8 {
		return fmt.Errorf("неправильный формат даты")
	}
	next := ""
	if t.Repeat != "" {
		next, err = schedule.NextDate(now, t.Date, t.Repeat)
		if err != nil {
			return err
		}
	}
	today := now.Format(schedule.DateFormat)
	if t.Date < today {
		if t.Repeat == "" {
			t.Date = today
		} else {
			t.Date = next
		}
	}
	return nil
}

func (s *Server) storageError(w http.ResponseWriter, err error) {
	log.Printf("task storage: %v", err)
	fail(w, http.StatusBadRequest, db.PublicError(err))
}

func (s *Server) nextDate(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodGet) {
		return
	}
	now := time.Now()
	if value := r.URL.Query().Get("now"); value != "" {
		var err error
		now, err = time.Parse(schedule.DateFormat, value)
		if err != nil {
			http.Error(w, "неправильная дата now", http.StatusBadRequest)
			return
		}
	}
	next, err := schedule.NextDate(now, r.URL.Query().Get("date"), r.URL.Query().Get("repeat"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=UTF-8")
	fmt.Fprint(w, next)
}

func (s *Server) tasks(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodGet) {
		return
	}
	tasks, err := s.store.Tasks(r.Context(), r.URL.Query().Get("search"))
	if err != nil {
		s.storageError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks})
}

func (s *Server) task(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost, http.MethodPut:
		var t db.Task
		if err := decode(w, r, &t); err != nil {
			fail(w, 400, err.Error())
			return
		}
		if r.Method == http.MethodPut && !validID(t.ID) {
			fail(w, 400, "Неверный идентификатор")
			return
		}
		if err := checkTask(&t, time.Now()); err != nil {
			fail(w, 400, err.Error())
			return
		}
		if r.Method == http.MethodPost {
			id, err := s.store.Add(r.Context(), t)
			if err != nil {
				s.storageError(w, err)
				return
			}
			writeJSON(w, 200, map[string]string{"id": strconv.FormatInt(id, 10)})
			return
		}
		if err := s.store.Update(r.Context(), t); err != nil {
			s.storageError(w, err)
			return
		}
		writeJSON(w, 200, struct{}{})
	case http.MethodGet, http.MethodDelete:
		id := r.URL.Query().Get("id")
		if !validID(id) {
			fail(w, 400, "Не указан корректный идентификатор")
			return
		}
		if r.Method == http.MethodGet {
			t, err := s.store.Get(r.Context(), id)
			if err != nil {
				s.storageError(w, err)
				return
			}
			writeJSON(w, 200, t)
			return
		}
		if err := s.store.Delete(r.Context(), id); err != nil {
			s.storageError(w, err)
			return
		}
		writeJSON(w, 200, struct{}{})
	default:
		w.Header().Set("Allow", "GET, POST, PUT, DELETE")
		fail(w, 405, "Метод не поддерживается")
	}
}

func (s *Server) done(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodPost) {
		return
	}
	id := r.URL.Query().Get("id")
	if !validID(id) {
		fail(w, 400, "Не указан корректный идентификатор")
		return
	}
	err := s.store.Complete(r.Context(), id, func(t db.Task) (string, error) { return schedule.NextDate(time.Now(), t.Date, t.Repeat) })
	if err != nil {
		s.storageError(w, err)
		return
	}
	writeJSON(w, 200, struct{}{})
}
