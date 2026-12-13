package run

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/burhon97/seniorkit/cli/internal/detect"
)

// Each task of a run gets its own database on the server the project
// already runs, so parallel tasks never see each other's test data and the
// user's own database is never touched: one server, no new containers.

// Database engines a task can get its own database on.
const (
	dbPostgres = "postgres"
	dbMySQL    = "mysql"
	dbSQLite   = "sqlite"
)

// dbConnectTimeout bounds every connection to the user's database server.
const dbConnectTimeout = 5 * time.Second

// TaskDB is the database a task works in, recorded so it is dropped after
// the task is merged and reused when a paused task continues.
type TaskDB struct {
	Engine string `json:"engine"`
	Name   string `json:"name"`             // the task's database (or SQLite file)
	From   string `json:"from"`             // the project's database it was made from
	Copied bool   `json:"copied,omitempty"` // starts as a copy of From; otherwise empty
}

// DatabaseReport says how the run's tasks get their database.
type DatabaseReport struct {
	Engine string `json:"engine,omitempty"`
	Name   string `json:"name,omitempty"` // the project's database
	// PerTask: every task gets its own database on the running server.
	PerTask bool `json:"perTask"`
	// Why the tasks share the database and run one at a time instead.
	Why string `json:"why,omitempty"`
}

// dbSource is how the project connects to its database, read from its env
// files.
type dbSource struct {
	Engine   string
	Dir      string // the package directory (relative to the root) of the env file
	File     string // the env file it came from, relative to the root
	Host     string
	Port     string
	User     string
	Password string
	Name     string     // the database (SQLite: the path as written)
	Params   url.Values // URL query parameters, such as sslmode
	// urlKeys hold a URL to this database (DATABASE_URL, DIRECT_URL, ...),
	// with their values as written; nameKey holds its name (DB_DATABASE).
	urlKeys map[string]string
	nameKey string
}

// envNames are the env files read, most specific first; the first that
// configures a database wins.
var envNames = []string{".env.local", ".env.development.local", ".env.development", ".env"}

var envLine = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*?)\s*$`)

// readEnv parses a dotenv file: KEY=VALUE lines, quotes removed, comments
// and blank lines skipped. It returns the keys in file order too.
func readEnv(path string) (map[string]string, []string) {
	f, err := os.Open(path) //nolint:gosec // G304: an env file under the project root
	if err != nil {
		return nil, nil
	}
	defer func() { _ = f.Close() }()
	vals, order := map[string]string{}, []string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := envLine.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		v := envValue(m[2])
		if _, seen := vals[m[1]]; !seen {
			order = append(order, m[1])
		}
		vals[m[1]] = v
	}
	return vals, order
}

// envValue is a raw dotenv value without its quotes or trailing comment.
func envValue(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	if i := strings.Index(v, " #"); i >= 0 {
		return strings.TrimSpace(v[:i])
	}
	return v
}

// engineOf maps a URL scheme or DB_CONNECTION value to an engine.
func engineOf(s string) string {
	s, _, _ = strings.Cut(strings.ToLower(s), "+") // postgresql+asyncpg, mysql+pymysql
	switch s {
	case "postgres", "postgresql", "pgsql", "pg":
		return dbPostgres
	case "mysql", "mysql2", "mariadb":
		return dbMySQL
	case "sqlite", "sqlite3", "file":
		return dbSQLite
	}
	return ""
}

// parseDBURL reads a database URL; ok is false for anything else.
func parseDBURL(v string) (dbSource, bool) {
	scheme, rest, found := strings.Cut(v, ":")
	if !found {
		return dbSource{}, false
	}
	eng := engineOf(scheme)
	if eng == "" {
		return dbSource{}, false
	}
	if eng == dbSQLite {
		p := strings.TrimPrefix(rest, "//")
		p, _, _ = strings.Cut(p, "?")
		if p == "" || p == ":memory:" {
			return dbSource{}, false
		}
		return dbSource{Engine: eng, Name: p}, true
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" {
		return dbSource{}, false
	}
	s := dbSource{Engine: eng, Host: u.Hostname(), Port: u.Port(), Name: strings.TrimPrefix(u.Path, "/"), Params: u.Query()}
	if u.User != nil {
		s.User = u.User.Username()
		s.Password, _ = u.User.Password()
	}
	if s.Name == "" {
		return dbSource{}, false
	}
	return s, true
}

// sqlEngines are the database engines the project's stack uses (from the
// detected facets), so a project known to have a database is never run in
// parallel on one SeniorKit could not find.
func sqlEngines(scopes []detect.Workspace) []string {
	var out []string
	for _, w := range scopes {
		for _, key := range []string{"database", "db"} {
			for _, v := range w.Facets[key] {
				if e := engineOf(v); e != "" && !slices.Contains(out, e) {
					out = append(out, e)
				}
			}
		}
	}
	return out
}

// findDatabase finds how the project connects to its SQL database, from the
// env files of each package directory. found is false when none configures
// one.
func findDatabase(root string, dirs []string, engines []string) (dbSource, bool) {
	for _, d := range dirs {
		for _, name := range envNames {
			rel := filepath.Join(d, name)
			vals, order := readEnv(filepath.Join(root, rel))
			if s, ok := sourceFrom(vals, order, engines); ok {
				s.Dir, s.File = d, rel
				return s, true
			}
		}
	}
	return dbSource{}, false
}

// urlKeyRe names the keys read first for a database URL.
var urlKeyRe = regexp.MustCompile(`^(?:[A-Z0-9_]*_)?(?:DATABASE|DB)_URL$|^(?:POSTGRES|MYSQL)_URL$`)

func sourceFrom(vals map[string]string, order []string, engines []string) (dbSource, bool) {
	// A URL: the conventional keys first, then any key holding one.
	var keys []string
	for _, k := range order {
		if urlKeyRe.MatchString(k) {
			keys = append(keys, k)
		}
	}
	for _, k := range order {
		if !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	for _, k := range keys {
		s, ok := parseDBURL(vals[k])
		if !ok || (!urlKeyRe.MatchString(k) && s.Engine == dbSQLite) {
			continue // a file: value under any other key is not a database
		}
		// Every key with a URL to the same database moves with it
		// (Prisma's DIRECT_URL, for example).
		s.urlKeys = map[string]string{}
		for _, k2 := range order {
			if o, ok := parseDBURL(vals[k2]); ok && o.Engine == s.Engine && o.Host == s.Host && o.Port == s.Port && o.Name == s.Name {
				s.urlKeys[k2] = vals[k2]
			}
		}
		return s, true
	}
	// Separate settings: DB_CONNECTION, DB_HOST, DB_DATABASE (Laravel and
	// many others).
	nameKey := ""
	for _, k := range []string{"DB_DATABASE", "DB_NAME"} {
		if vals[k] != "" {
			nameKey = k
			break
		}
	}
	if nameKey == "" {
		return dbSource{}, false
	}
	eng := engineOf(vals["DB_CONNECTION"])
	if eng == "" && len(engines) == 1 {
		eng = engines[0]
	}
	if eng == "" {
		return dbSource{}, false
	}
	user := vals["DB_USERNAME"]
	if user == "" {
		user = vals["DB_USER"]
	}
	return dbSource{Engine: eng, Host: vals["DB_HOST"], Port: vals["DB_PORT"], User: user, Password: vals["DB_PASSWORD"],
		Name: vals[nameKey], nameKey: nameKey}, true
}

// local reports whether the server is on this computer: SeniorKit never
// creates or drops databases anywhere else.
func (s dbSource) local() bool {
	switch strings.ToLower(s.Host) {
	case "", "localhost", "127.0.0.1", "::1":
		return true
	}
	ip := net.ParseIP(s.Host)
	return ip != nil && ip.IsLoopback()
}

func (s dbSource) host() string {
	if s.Host == "" {
		return "127.0.0.1"
	}
	return s.Host
}

func (s dbSource) port() string {
	if s.Port != "" {
		return s.Port
	}
	if s.Engine == dbMySQL {
		return "3306"
	}
	return "5432"
}

// engineName is the engine in the user's words.
func engineName(e string) string {
	return map[string]string{dbPostgres: "Postgres", dbMySQL: "MySQL", dbSQLite: "SQLite"}[e]
}

// taskDBSuffix marks the databases SeniorKit made; only those are dropped.
const taskDBSuffix = "_sk_"

var nonIdent = regexp.MustCompile(`[^a-z0-9_]+`)

// taskDBName is the task's database: the project's name, _sk_, and the
// task id (myapp_sk_t3), within the 63 characters Postgres and MySQL allow.
func taskDBName(from, taskID string) string {
	id := nonIdent.ReplaceAllString(strings.ToLower(taskID), "")
	if id == "" {
		id = "task"
	}
	base := strings.Trim(nonIdent.ReplaceAllString(strings.ToLower(from), "_"), "_")
	if base == "" {
		base = "app"
	}
	if limit := 63 - len(taskDBSuffix) - len(id); len(base) > limit {
		base = base[:max(limit, 1)]
	}
	return base + taskDBSuffix + id
}

var taskDBRe = regexp.MustCompile(`^[a-z0-9_]+` + taskDBSuffix + `[a-z0-9]+$`)

// isTaskDBName reports a name SeniorKit made for a task.
func isTaskDBName(name string) bool { return taskDBRe.MatchString(name) }

// dbServer creates and drops databases on the user's running server.
type dbServer interface {
	Ping(ctx context.Context) error
	// Create makes name, as a copy of from when the server can; copied says
	// whether it did. An existing name is kept (a paused task continues).
	Create(ctx context.Context, name, from string) (copied bool, err error)
	Drop(ctx context.Context, name string) error
}

// openServer connects to the source's server; nil for SQLite, which has none.
var openServer = func(s dbSource) dbServer {
	switch s.Engine {
	case dbPostgres:
		return pgServer{s}
	case dbMySQL:
		return mysqlServer{s}
	}
	return nil
}

type pgServer struct{ s dbSource }

// connect opens the maintenance database (postgres, else template1): never
// the project's own, which would stop it being copied.
func (p pgServer) connect(ctx context.Context) (*pgx.Conn, error) {
	var last error
	for _, db := range []string{"postgres", "template1"} {
		u := url.URL{Scheme: "postgres", Host: net.JoinHostPort(p.s.host(), p.s.port()), Path: "/" + db}
		if p.s.User != "" {
			u.User = url.UserPassword(p.s.User, p.s.Password)
		}
		q := url.Values{}
		for k, v := range p.s.Params {
			if k == "sslmode" || k == "sslrootcert" || k == "options" {
				q[k] = v
			}
		}
		q.Set("connect_timeout", strconv.Itoa(int(dbConnectTimeout.Seconds())))
		u.RawQuery = q.Encode()
		cfg, err := pgx.ParseConfig(u.String())
		if err != nil {
			return nil, err
		}
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

func (p pgServer) Ping(ctx context.Context) error {
	conn, err := p.connect(ctx)
	if err != nil {
		return err
	}
	return conn.Close(ctx)
}

func (p pgServer) Create(ctx context.Context, name, from string) (bool, error) {
	conn, err := p.connect(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	var exists bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", name).Scan(&exists); err != nil {
		return false, err
	}
	if exists {
		return false, errExists
	}
	id := pgx.Identifier{name}.Sanitize()
	// A copy needs nobody connected to the project's database (the user's
	// dev server usually is); then the task starts empty and migrates.
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+id+" TEMPLATE "+pgx.Identifier{from}.Sanitize()); err == nil {
		return true, nil
	}
	_, err = conn.Exec(ctx, "CREATE DATABASE "+id)
	return false, err
}

func (p pgServer) Drop(ctx context.Context, name string) error {
	conn, err := p.connect(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	id := pgx.Identifier{name}.Sanitize()
	// FORCE (Postgres 13+) closes connections a dev server left open.
	if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+id+" WITH (FORCE)"); err != nil {
		var pe *pgconn.PgError
		if !errors.As(err, &pe) || pe.Code != "42601" { // syntax error: an older server
			return err
		}
		_, err = conn.Exec(ctx, "DROP DATABASE IF EXISTS "+id)
		return err
	}
	return nil
}

type mysqlServer struct{ s dbSource }

func (m mysqlServer) open() (*sql.DB, error) {
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd = m.s.User, m.s.Password
	cfg.Net, cfg.Addr = "tcp", net.JoinHostPort(m.s.host(), m.s.port())
	cfg.Timeout = dbConnectTimeout
	cfg.AllowNativePasswords = true
	conn, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(conn)
	db.SetMaxOpenConns(1)
	return db, nil
}

func (m mysqlServer) Ping(ctx context.Context) error {
	db, err := m.open()
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return db.PingContext(ctx)
}

// quoteMySQL quotes an identifier; names are [a-z0-9_] already.
func quoteMySQL(name string) string { return "`" + strings.ReplaceAll(name, "`", "``") + "`" }

func (m mysqlServer) Create(ctx context.Context, name, _ string) (bool, error) {
	db, err := m.open()
	if err != nil {
		return false, err
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = ?", name).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		return false, errExists
	}
	// MySQL has no database templates: the task starts empty and migrates.
	_, err = db.ExecContext(ctx, "CREATE DATABASE "+quoteMySQL(name))
	return false, err
}

func (m mysqlServer) Drop(ctx context.Context, name string) error {
	db, err := m.open()
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	_, err = db.ExecContext(ctx, "DROP DATABASE IF EXISTS "+quoteMySQL(name))
	return err
}

// errExists: the task's database is already there, from a run that stopped.
var errExists = errors.New("the task's database already exists")

// planDatabase decides, before any task starts, how the tasks get their
// database: one each on the running server, or, when SeniorKit cannot make
// that safely, the shared one with one task at a time.
func (r *runner) planDatabase(ctx context.Context) {
	engines := sqlEngines(r.scopes)
	src, found := findDatabase(r.repo.Root, r.envDirs(), engines)
	r.dbSrc, r.dbFound = src, found
	rep := &DatabaseReport{}
	switch {
	case !found && len(engines) == 0:
		return // no SQL database: nothing to keep apart
	case !found:
		rep.Engine = engines[0]
		rep.Why = "SeniorKit could not find the " + engineName(engines[0]) + " connection in the project's env files (DATABASE_URL or DB_DATABASE)"
	default:
		rep.Engine, rep.Name = src.Engine, src.Name
		switch {
		case src.Engine == dbSQLite && !insideDir(r.repo.Root, sqlitePath(src, r.repo.Root)):
			rep.Why = errSQLiteOutside.Error()
		case src.Engine == dbSQLite:
			rep.PerTask = true
		case !src.local():
			rep.Why = "its database server (" + src.Host + ") is not on this computer, and SeniorKit only makes databases on a local one"
		default:
			ctx, cancel := context.WithTimeout(ctx, dbConnectTimeout+time.Second)
			defer cancel()
			if err := openServer(src).Ping(ctx); err != nil {
				rep.Why = fmt.Sprintf("its %s server at %s:%s is not reachable (%s); start it, then run again to build in parallel",
					engineName(src.Engine), src.host(), src.port(), short(err.Error()))
			} else {
				rep.PerTask = true
			}
		}
	}
	if !rep.PerTask {
		r.dbSerial = rep.Why
	}
	r.report.Database = rep
}

// envDirs are the package directories whose env files are read and copied.
func (r *runner) envDirs() []string {
	dirs := []string{"."}
	for _, w := range r.scopes {
		if w.Dir != "" {
			dirs = append(dirs, w.Dir)
		}
	}
	return dirs
}

// errDBWait: the task's database could not be made, so it waits until it
// can run alone on the shared one.
var errDBWait = errors.New("waits to run alone, sharing the project's database")

// taskDatabase gives a starting task its own database and returns the
// environment that points the task at it. When that fails, the run falls
// back to one task at a time on the shared database: the task starts now
// only if nothing else runs.
func (r *runner) taskDatabase(ctx context.Context, run *TaskRun) ([]string, error) {
	if !r.dbFound || r.dbSerial != "" {
		if r.dbSerial != "" && len(r.workers) > 0 {
			return nil, errDBWait
		}
		return nil, nil
	}
	src := r.dbSrc
	if run.DB == nil {
		db, err := r.createTaskDB(ctx, src, run)
		if err != nil {
			r.dbSerial = fmt.Sprintf("SeniorKit could not make a database for %s (%s)", run.ID, short(err.Error()))
			r.report.Database.PerTask, r.report.Database.Why = false, r.dbSerial
			fmt.Fprintf(r.opts.Progress, "%s: %s, so the tasks share the project's database and run one at a time\n", run.ID, r.dbSerial)
			if len(r.workers) > 0 {
				return nil, errDBWait
			}
			return nil, nil
		}
		run.DB = db
	}
	return pointEnv(ctx, src, run.DB.Name, run.Dir)
}

func (r *runner) createTaskDB(ctx context.Context, src dbSource, run *TaskRun) (*TaskDB, error) {
	if src.Engine == dbSQLite {
		return copySQLite(src, run.Dir, r.repo.Root)
	}
	name := taskDBName(src.Name, run.ID)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute) // a copy of a large database takes a while
	defer cancel()
	copied, err := openServer(src).Create(ctx, name, src.Name)
	switch {
	case errors.Is(err, errExists):
		// Left by a run that stopped before recording it: it is this task's.
	case err != nil:
		return nil, err
	}
	return &TaskDB{Engine: src.Engine, Name: name, From: src.Name, Copied: copied}, nil
}

// sqlitePath resolves a SQLite path as written in an env file: relative to
// the env file's folder, or to a prisma/ folder beside it (Prisma reads it
// relative to its schema). The first that exists wins; else the first.
func sqlitePath(src dbSource, root string) string {
	if filepath.IsAbs(src.Name) {
		return src.Name
	}
	base := filepath.Join(root, src.Dir)
	cands := []string{filepath.Join(base, src.Name), filepath.Join(base, "prisma", src.Name)}
	for _, c := range cands {
		if fi, err := os.Stat(c); err == nil && fi.Mode().IsRegular() {
			return c
		}
	}
	return cands[0]
}

// insideDir reports whether path is dir or below it.
func insideDir(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// errSQLiteOutside: the env file names a SQLite file outside the project.
// An env file can come with a cloned repository, so SeniorKit never copies
// a file it names from elsewhere (a key, say) into a task's folder.
var errSQLiteOutside = errors.New("its SQLite file is outside the project, so SeniorKit does not copy it")

// sqliteHeader starts every SQLite database file.
const sqliteHeader = "SQLite format 3\x00"

// checkSQLiteFile reports whether path, after symlinks, is a regular file
// inside root that is a SQLite database (or empty, as a new one is).
func checkSQLiteFile(root, path string) error {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	if !insideDir(realRoot, real) {
		return errSQLiteOutside
	}
	fi, err := os.Stat(real)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	if fi.Size() == 0 {
		return nil
	}
	f, err := os.Open(real) //nolint:gosec // G304: checked to be inside the project
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, len(sqliteHeader))
	if _, err := io.ReadFull(f, head); err != nil || string(head) != sqliteHeader {
		return fmt.Errorf("%s is not a SQLite database", path)
	}
	return nil
}

// checkInside reports whether path, after symlinks, is a regular file
// inside root.
func checkInside(root, path string) error {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(real); err != nil || !fi.Mode().IsRegular() || !insideDir(realRoot, real) {
		return errSQLiteOutside
	}
	return nil
}

// copySQLite gives the task a copy of the project's SQLite file inside its
// worktree, at the same place, so the URL as written points at the copy.
// Only a SQLite file inside the project is copied, never one elsewhere.
func copySQLite(src dbSource, wt, root string) (*TaskDB, error) {
	from := sqlitePath(src, root)
	if !insideDir(root, from) {
		return nil, errSQLiteOutside
	}
	rel, _ := filepath.Rel(root, from)
	to := filepath.Join(wt, rel)
	db := &TaskDB{Engine: dbSQLite, Name: to, From: from}
	if _, err := os.Stat(to); err == nil {
		db.Copied = true // committed, or copied before the run paused
		return db, nil
	}
	if _, statErr := os.Lstat(from); statErr != nil {
		return db, nil //nolint:nilerr // no file yet: the task creates its own by migrating
	}
	if err := checkSQLiteFile(root, from); err != nil {
		return nil, err
	}
	for _, sfx := range []string{"", "-wal", "-shm"} {
		if _, err := os.Lstat(from + sfx); err != nil {
			continue
		}
		if sfx != "" {
			if err := checkInside(root, from+sfx); err != nil {
				return nil, err
			}
		}
		if err := copyFile(from+sfx, to+sfx); err != nil {
			return nil, err
		}
	}
	db.Copied = true
	return db, nil
}

// pointEnv returns the environment that points a task at its database, and
// rewrites the same keys in the worktree's untracked env files (copied from
// the user's checkout, ignored by git), for apps that let a file override
// the environment. Tracked files are never changed: a task could commit them.
func pointEnv(ctx context.Context, src dbSource, name, wt string) ([]string, error) {
	vals := map[string]string{}
	switch {
	case src.Engine == dbSQLite:
		// A relative path already leads to the worktree's own copy; an
		// absolute one still leads to the user's file, so it is pointed at
		// the copy.
		if !filepath.IsAbs(src.Name) {
			return nil, nil
		}
		if src.nameKey != "" {
			vals[src.nameKey] = name
		}
		for k, v := range src.urlKeys {
			scheme, _, _ := strings.Cut(v, ":")
			vals[k] = scheme + ":" + name
		}
	case src.nameKey != "":
		vals[src.nameKey] = name
	default:
		for k, v := range src.urlKeys {
			nv, err := renameInURL(v, name)
			if err != nil {
				return nil, err
			}
			vals[k] = nv
		}
	}
	if len(vals) == 0 {
		return nil, nil
	}
	if err := rewriteEnvFile(ctx, filepath.Join(wt, src.File), vals, src); err != nil {
		return nil, err
	}
	env := make([]string, 0, len(vals))
	for _, k := range slices.Sorted(maps.Keys(vals)) {
		env = append(env, k+"="+vals[k])
	}
	return env, nil
}

// renameInURL swaps the database in a URL, keeping everything else as
// written.
func renameInURL(v, name string) (string, error) {
	u, err := url.Parse(v)
	if err != nil {
		return "", err
	}
	u.Path, u.RawPath = "/"+name, ""
	return u.String(), nil
}

// rewriteEnvFile sets keys in an untracked env file of the worktree: the
// copy of the user's file, never theirs (and never a tracked one, which
// the copy step does not write and git would show as changed).
func rewriteEnvFile(ctx context.Context, path string, vals map[string]string, src dbSource) error {
	if _, err := os.Stat(path); err != nil {
		return nil //nolint:nilerr // no file: the environment carries it
	}
	if tracked(ctx, path) {
		return nil
	}
	data, err := os.ReadFile(path) //nolint:gosec // G304: the worktree's own env file
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	for i, l := range lines {
		m := envLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		nv, ok := vals[m[1]]
		if !ok {
			continue
		}
		// Only a line with the value SeniorKit read moves: a later line
		// of the same key pointing elsewhere is left alone.
		old := src.urlKeys[m[1]]
		if m[1] == src.nameKey {
			old = src.Name
		}
		if envValue(m[2]) != old {
			continue
		}
		prefix := l[:strings.Index(l, m[1])+len(m[1])]
		lines[i] = prefix + "=" + strconv.Quote(nv)
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600) //nolint:gosec // G703: the worktree's own env file
}

// tracked reports whether git tracks path, in the worktree it lives in.
func tracked(ctx context.Context, path string) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := git(ctx, filepath.Dir(path), "ls-files", "--error-unmatch", filepath.Base(path))
	return err == nil
}

// dropTaskDB removes the task's database after its work is merged. Only a
// database SeniorKit made (its name ends in _sk_ and the task id) on this
// computer is dropped; a SQLite copy goes with the worktree.
func (r *runner) dropTaskDB(ctx context.Context, run *TaskRun) {
	db := run.DB
	if db == nil || db.Engine == dbSQLite || !r.dbFound || r.dbSrc.Engine != db.Engine || !r.dbSrc.local() ||
		!isTaskDBName(db.Name) || db.Name != taskDBName(db.From, run.ID) || db.Name == r.dbSrc.Name {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if err := openServer(r.dbSrc).Drop(ctx, db.Name); err != nil {
		fmt.Fprintf(r.opts.Progress, "%s: could not drop its database %s (%s); drop it yourself when you like\n", run.ID, db.Name, short(err.Error()))
		return
	}
	run.DB = nil
}

// dbPrompt tells the session which database is its own.
func dbPrompt(db *TaskDB, src dbSource, serial bool) string {
	switch {
	case db != nil && db.Engine == dbSQLite:
		s := "This task has its own copy of the project's SQLite database inside this folder, which the database settings already lead to; the user's own file is never touched. "
		if !db.Copied {
			s += "There was no database file to copy, so run the project's migrations (and its seed, if it has one) first. "
		}
		return s + "Never start a database server or container, and pass this on to every agent you brief.\n"
	case db != nil:
		s := fmt.Sprintf("This task has its own database, `%s`, on the project's %s server that is already running: the environment (and the env files of this folder) already point to it. ", db.Name, engineName(db.Engine))
		if db.Copied {
			s += fmt.Sprintf("It starts as a copy of `%s`. ", db.From)
		} else {
			s += "It starts empty: run the project's migrations (and its seed, if it has one) against it first. "
		}
		return s + fmt.Sprintf("Use only it: never connect to `%s` or change the env files' database settings, never start another database server or container, and pass this on to every agent you brief, including test-writer and qa-engineer.\n", db.From)
	case serial && src.Name != "":
		return fmt.Sprintf("No other task runs at the same time, so use the project's %s database `%s` that is already running; never start another database server or container, and pass this on to every agent you brief.\n", engineName(src.Engine), src.Name)
	case serial:
		return "No other task runs at the same time, so use the project's database that is already running; never start another database server or container, and pass this on to every agent you brief.\n"
	}
	return ""
}
