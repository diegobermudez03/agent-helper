// Package store persiste proyectos, chats y ejecuciones en SQLite. El motor es
// el único proceso que abre la base en escritura.
//
// Toda actualización de una ejecución o de una acción es condicional al estado
// que el llamador leyó (compare-and-swap). Si otro actor lo cambió antes (por
// ejemplo, una cancelación desde otro proceso), la escritura falla con
// *StateChangedError y nada se pisa.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // driver "sqlite", Go puro (ADR-0001)
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Store es la base local. Es seguro para uso concurrente.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// Options configura Open.
type Options struct {
	// Now sustituye al reloj (pruebas).
	Now func() time.Time
}

// Open abre o crea la base en path y aplica las migraciones pendientes. Si el
// archivo no existe, lo crea con permisos 0600.
func Open(ctx context.Context, file string, opts Options) (*Store, error) {
	if file == "" {
		return nil, errors.New("store: empty database path")
	}
	if f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o600); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	} else {
		f.Close()
	}
	q := url.Values{}
	for _, p := range []string{"foreign_keys(1)", "busy_timeout(5000)", "journal_mode(WAL)", "synchronous(FULL)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate")
	// URI de SQLite: '%', '?' y '#' del nombre se escapan; SQLite decodifica %XX.
	escaped := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(file)
	db, err := sql.Open("sqlite", "file:"+escaped+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	// Una sola conexión: el motor serializa sus escrituras y así no hay
	// bloqueos entre conexiones del mismo proceso.
	db.SetMaxOpenConns(1)
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	s := &Store{db: db, now: now}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close cierra la base.
func (s *Store) Close() error { return s.db.Close() }

// SchemaVersion devuelve la versión del esquema aplicada.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, err
}

type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return nil, err
	}
	var ms []migration
	for _, e := range entries {
		name := e.Name()
		num, _, ok := strings.Cut(name, "_")
		v, err := strconv.Atoi(num)
		if !ok || err != nil || v <= 0 {
			return nil, fmt.Errorf("store: bad migration name %q", name)
		}
		body, err := migrationFiles.ReadFile(path.Join("migrations", name))
		if err != nil {
			return nil, err
		}
		ms = append(ms, migration{version: v, name: name, sql: string(body)})
	}
	slices.SortFunc(ms, func(a, b migration) int { return a.version - b.version })
	for i, m := range ms {
		if m.version != i+1 {
			return nil, fmt.Errorf("store: migrations must be numbered 1..n without gaps (found %s)", m.name)
		}
	}
	return ms, nil
}

// migrate aplica cada migración pendiente en su propia transacción y sube
// PRAGMA user_version. Una base con una versión más nueva que la del binario
// se rechaza para no corromperla.
func (s *Store) migrate(ctx context.Context) error {
	ms, err := loadMigrations()
	if err != nil {
		return err
	}
	cur, err := s.SchemaVersion(ctx)
	if err != nil {
		return fmt.Errorf("store: read schema version: %w", err)
	}
	if cur > len(ms) {
		return fmt.Errorf("store: database schema version %d is newer than this engine supports (%d); update the app", cur, len(ms))
	}
	for _, m := range ms[cur:] {
		if err := s.apply(ctx, m); err != nil {
			return fmt.Errorf("store: migration %s: %w", m.name, err)
		}
	}
	return nil
}

// fkOffHeader marca una migración que reconstruye tablas: se aplica con las
// claves foráneas apagadas (si no, borrar la tabla vieja borraría en cascada
// sus filas hijas) y se confirma solo si foreign_key_check sale limpio.
const fkOffHeader = "-- foreign_keys: off"

// apply aplica una migración en su propia transacción, en una conexión fija
// (el pragma foreign_keys es por conexión y no cambia dentro de una
// transacción).
func (s *Store) apply(ctx context.Context, m migration) (err error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if strings.HasPrefix(m.sql, fkOffHeader) {
		if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
			return err
		}
		defer func() {
			if _, ferr := conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA foreign_keys = ON"); ferr != nil && err == nil {
				err = ferr
			}
		}()
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	broken := rows.Next()
	rows.Close()
	if broken {
		return errors.New("foreign key check failed")
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.version)); err != nil {
		return err
	}
	return tx.Commit()
}

// Errores comunes.
var (
	ErrNotFound = errors.New("not found")
	// ErrChatBusy: la conversación ya tiene una ejecución sin terminar.
	ErrChatBusy = errors.New("chat already has an active run")
)

// StateChangedError indica que el estado guardado ya no es el esperado.
type StateChangedError struct {
	Entity  string // "run" o "action"
	ID      string
	Want    string
	Current string
}

func (e *StateChangedError) Error() string {
	return fmt.Sprintf("store: %s %s is %q, expected %q", e.Entity, e.ID, e.Current, e.Want)
}

// AsStateChanged extrae un *StateChangedError.
func AsStateChanged(err error) (*StateChangedError, bool) {
	var e *StateChangedError
	return e, errors.As(err, &e)
}

// NewID genera un identificador aleatorio con prefijo, por ejemplo "run_1a2b…".
func NewID(prefix string) string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand no falla en las plataformas soportadas
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}

func (s *Store) ms() int64 { return s.now().UnixMilli() }

// querier es lo común entre *sql.DB y *sql.Tx.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Tx es una transacción del store. Sus métodos son los mismos que los del
// Store, pero se confirman juntos.
type Tx struct {
	s *Store
	q querier
}

// Update ejecuta fn en una transacción; se confirma si fn devuelve nil.
func (s *Store) Update(ctx context.Context, fn func(*Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(&Tx{s: s, q: tx}); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *Store) direct() *Tx { return &Tx{s: s, q: s.db} }

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}
