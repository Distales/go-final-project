// Package db stores scheduler tasks in SQLite.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type Task struct {
	ID      string `json:"id"`
	Date    string `json:"date"`
	Title   string `json:"title"`
	Comment string `json:"comment"`
	Repeat  string `json:"repeat"`
}

type Store struct{ DB *sql.DB }

func Open(path string) (*Store, error) {
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	conn.SetMaxIdleConns(1)
	_, err = conn.Exec(`PRAGMA busy_timeout=5000;
 CREATE TABLE IF NOT EXISTS scheduler (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 date CHAR(8) NOT NULL,
 title VARCHAR(255) NOT NULL,
 comment TEXT NOT NULL DEFAULT '',
 repeat VARCHAR(128) NOT NULL DEFAULT '' CHECK(length(repeat)<=128));
 CREATE INDEX IF NOT EXISTS scheduler_date_idx ON scheduler(date);`)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return &Store{DB: conn}, nil
}

func (s *Store) Close() error { return s.DB.Close() }

func (s *Store) Add(ctx context.Context, t Task) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO scheduler(date,title,comment,repeat) VALUES(?,?,?,?)`, t.Date, t.Title, t.Comment, t.Repeat)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) Get(ctx context.Context, id string) (Task, error) {
	var t Task
	err := s.DB.QueryRowContext(ctx, `SELECT id,date,title,comment,repeat FROM scheduler WHERE id=?`, id).Scan(&t.ID, &t.Date, &t.Title, &t.Comment, &t.Repeat)
	return t, err
}

func (s *Store) Tasks(ctx context.Context, search string) ([]Task, error) {
	query := `SELECT id,date,title,comment,repeat FROM scheduler`
	args := []any{}
	if search != "" {
		if date, err := time.Parse("02.01.2006", search); err == nil {
			query += ` WHERE date=?`
			args = append(args, date.Format("20060102"))
		} else {
			query += ` WHERE instr(title,?)>0 OR instr(comment,?)>0`
			args = append(args, search, search)
		}
	}
	query += ` ORDER BY date,id LIMIT 50`
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := make([]Task, 0)
	for rows.Next() {
		var t Task
		if err = rows.Scan(&t.ID, &t.Date, &t.Title, &t.Comment, &t.Repeat); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func changed(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) Update(ctx context.Context, t Task) error {
	return changed(s.DB.ExecContext(ctx, `UPDATE scheduler SET date=?,title=?,comment=?,repeat=? WHERE id=?`, t.Date, t.Title, t.Comment, t.Repeat, t.ID))
}

func (s *Store) Delete(ctx context.Context, id string) error {
	return changed(s.DB.ExecContext(ctx, `DELETE FROM scheduler WHERE id=?`, id))
}

// Complete reads and updates the task in one transaction so repeated concurrent
// completion requests cannot overwrite a newer recurrence date.
func (s *Store) Complete(ctx context.Context, id string, next func(Task) (string, error)) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var t Task
	err = tx.QueryRowContext(ctx, `SELECT id,date,title,comment,repeat FROM scheduler WHERE id=?`, id).Scan(&t.ID, &t.Date, &t.Title, &t.Comment, &t.Repeat)
	if err != nil {
		return err
	}
	if t.Repeat == "" {
		_, err = tx.ExecContext(ctx, `DELETE FROM scheduler WHERE id=?`, id)
	} else {
		var date string
		date, err = next(t)
		if err == nil {
			_, err = tx.ExecContext(ctx, `UPDATE scheduler SET date=? WHERE id=?`, date, id)
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func PublicError(err error) string {
	if errors.Is(err, sql.ErrNoRows) {
		return "Задача не найдена"
	}
	return fmt.Sprint(err)
}
