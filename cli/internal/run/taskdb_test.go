//go:build unix

package run

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/burhon97/seniorkit/cli/internal/detect"
)

func TestFindDatabase(t *testing.T) {
	cases := []struct {
		name, env string
		engines   []string
		want      dbSource
		keys      []string
		found     bool
	}{
		{name: "postgres url", env: "SECRET=x\nDATABASE_URL=postgres://app:pw@localhost:5432/myapp?sslmode=disable\n",
			want: dbSource{Engine: dbPostgres, Host: "localhost", Port: "5432", User: "app", Password: "pw", Name: "myapp"}, keys: []string{"DATABASE_URL"}, found: true},
		{name: "quoted, with Prisma's direct url", env: "DATABASE_URL=\"postgresql://app@127.0.0.1/shop\"\nDIRECT_URL='postgresql://app@127.0.0.1/shop'\nSHADOW_DATABASE_URL=postgresql://app@127.0.0.1/shadow\n",
			want: dbSource{Engine: dbPostgres, Host: "127.0.0.1", User: "app", Name: "shop"}, keys: []string{"DATABASE_URL", "DIRECT_URL"}, found: true},
		{name: "sqlalchemy driver", env: "DATABASE_URL=mysql+pymysql://root:root@localhost:3306/blog\n",
			want: dbSource{Engine: dbMySQL, Host: "localhost", Port: "3306", User: "root", Password: "root", Name: "blog"}, keys: []string{"DATABASE_URL"}, found: true},
		{name: "laravel", env: "APP_URL=http://localhost\nDB_CONNECTION=pgsql\nDB_HOST=127.0.0.1\nDB_PORT=5432\nDB_DATABASE=crm\nDB_USERNAME=sail\nDB_PASSWORD=secret\n",
			want: dbSource{Engine: dbPostgres, Host: "127.0.0.1", Port: "5432", User: "sail", Password: "secret", Name: "crm", nameKey: "DB_DATABASE"}, found: true},
		{name: "split, engine from the stack", env: "DB_NAME=app\nDB_USER=me\n", engines: []string{dbMySQL},
			want: dbSource{Engine: dbMySQL, User: "me", Name: "app", nameKey: "DB_NAME"}, found: true},
		{name: "prisma sqlite", env: "DATABASE_URL=\"file:./dev.db\"\n",
			want: dbSource{Engine: dbSQLite, Name: "./dev.db"}, keys: []string{"DATABASE_URL"}, found: true},
		{name: "a file: value under another key is no database", env: "UPLOADS=file:./uploads\n"},
		{name: "redis is not a SQL database", env: "REDIS_URL=redis://localhost:6379/0\n"},
		{name: "nothing", env: "PORT=3000\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, ".env"), []byte(c.env), 0o600); err != nil {
				t.Fatal(err)
			}
			got, found := findDatabase(root, []string{"."}, c.engines)
			if found != c.found {
				t.Fatalf("found %v, want %v (%+v)", found, c.found, got)
			}
			if !found {
				return
			}
			if got.Engine != c.want.Engine || got.Host != c.want.Host || got.Port != c.want.Port || got.User != c.want.User ||
				got.Password != c.want.Password || got.Name != c.want.Name || got.nameKey != c.want.nameKey || got.File != ".env" {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
			if keys := slices.Sorted(func(y func(string) bool) {
				for k := range got.urlKeys {
					if !y(k) {
						return
					}
				}
			}); !slices.Equal(keys, c.keys) {
				t.Errorf("url keys %v, want %v", keys, c.keys)
			}
		})
	}
}

func TestEnvLocalWinsOverEnv(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, ".env"), []byte("DATABASE_URL=postgres://a@localhost/fromenv\n"), 0o600)
	_ = os.WriteFile(filepath.Join(root, ".env.local"), []byte("DATABASE_URL=postgres://a@localhost/fromlocal\n"), 0o600)
	if got, _ := findDatabase(root, []string{"."}, nil); got.Name != "fromlocal" || got.File != ".env.local" {
		t.Errorf("got %+v", got)
	}
}

func TestTaskDBName(t *testing.T) {
	if got := taskDBName("myapp", "T-3"); got != "myapp_sk_t3" {
		t.Errorf("got %q", got)
	}
	if got := taskDBName("My-App.DB", "T-12"); got != "my_app_db_sk_t12" {
		t.Errorf("got %q", got)
	}
	long := taskDBName(strings.Repeat("x", 100), "T-123")
	if len(long) > 63 || !strings.HasSuffix(long, "_sk_t123") {
		t.Errorf("got %q (%d)", long, len(long))
	}
	for name, want := range map[string]bool{"myapp_sk_t3": true, "myapp": false, "myapp_sk_": false, "x; drop_sk_t1": false} {
		if isTaskDBName(name) != want {
			t.Errorf("isTaskDBName(%q) = %v", name, !want)
		}
	}
}

func TestRenameInURLKeepsTheRest(t *testing.T) {
	got, err := renameInURL("postgresql://app:p%40ss@localhost:5432/myapp?sslmode=disable&schema=public", "myapp_sk_t1")
	if err != nil || got != "postgresql://app:p%40ss@localhost:5432/myapp_sk_t1?sslmode=disable&schema=public" {
		t.Errorf("got %q, %v", got, err)
	}
}

// gitInit makes dir a repository that ignores env files.
func gitInit(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
}

func TestPointEnvRewritesOnlyTheUntrackedCopy(t *testing.T) {
	wt := t.TempDir()
	gitInit(t, wt)
	body := "# db\nexport DATABASE_URL=\"postgres://app@localhost/myapp\"\nOTHER=1\n"
	_ = os.WriteFile(filepath.Join(wt, ".env.local"), []byte(body), 0o600)
	src, _ := findDatabase(wt, []string{"."}, nil)
	env, err := pointEnv(context.Background(), src, "myapp_sk_t1", wt)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(env, []string{"DATABASE_URL=postgres://app@localhost/myapp_sk_t1"}) {
		t.Errorf("env %v", env)
	}
	data, _ := os.ReadFile(filepath.Join(wt, ".env.local"))
	if want := "# db\nexport DATABASE_URL=\"postgres://app@localhost/myapp_sk_t1\"\nOTHER=1\n"; string(data) != want {
		t.Errorf("file:\n%s", data)
	}

	// A tracked env file is left alone: the task could commit the change.
	tr := t.TempDir()
	gitInit(t, tr)
	_ = os.WriteFile(filepath.Join(tr, ".env"), []byte("DB_CONNECTION=mysql\nDB_DATABASE=crm\n"), 0o600)
	if out, err := exec.Command("git", "-C", tr, "add", ".env").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	src, _ = findDatabase(tr, []string{"."}, nil)
	env, err = pointEnv(context.Background(), src, "crm_sk_t2", tr)
	if err != nil || !slices.Equal(env, []string{"DB_DATABASE=crm_sk_t2"}) {
		t.Errorf("env %v, %v", env, err)
	}
	if data, _ := os.ReadFile(filepath.Join(tr, ".env")); string(data) != "DB_CONNECTION=mysql\nDB_DATABASE=crm\n" {
		t.Errorf("tracked file changed:\n%s", data)
	}
}

// fakeServer records what the run asks of the database server.
type fakeServer struct {
	mu      sync.Mutex
	down    bool
	created []string
	dropped []string
}

func (f *fakeServer) Ping(context.Context) error {
	if f.down {
		return errors.New("connection refused")
	}
	return nil
}

func (f *fakeServer) Create(_ context.Context, name, _ string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return false, errors.New("connection refused")
	}
	f.created = append(f.created, name)
	return true, nil
}

func (f *fakeServer) Drop(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropped = append(f.dropped, name)
	return nil
}

func useServer(t *testing.T, s *fakeServer) {
	t.Helper()
	old := openServer
	openServer = func(dbSource) dbServer { return s }
	t.Cleanup(func() { openServer = old })
}

// withEnv replaces the fixture's local env file before the run starts.
func (f *fixture) withEnv(t *testing.T, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, ".env.local"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) callLog(t *testing.T) string {
	t.Helper()
	data, _ := os.ReadFile(filepath.Join(f.state, "calls"))
	return string(data)
}

func TestEachTaskGetsItsOwnDatabase(t *testing.T) {
	f := newFixture(t, threeTasks)
	f.withEnv(t, "DATABASE_URL=postgres://app:pw@localhost:5432/myapp\n")
	srv := &fakeServer{}
	useServer(t, srv)
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged || s["T-3"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	if rep.Database == nil || !rep.Database.PerTask || rep.Database.Name != "myapp" {
		t.Errorf("database report %+v", rep.Database)
	}
	// They still ran in parallel.
	log := f.progress.String()
	if i, j := strings.Index(log, "T-2 About page: started"), strings.Index(log, "T-1 Contact page: merged"); i < 0 || j < 0 || i > j {
		t.Errorf("T-1 and T-2 did not run in parallel:\n%s", log)
	}
	calls := f.callLog(t)
	for _, id := range []string{"t1", "t2", "t3"} {
		if !strings.Contains(calls, "db=postgres://app:pw@localhost:5432/myapp_sk_"+id+" ") {
			t.Errorf("%s not pointed at its database:\n%s", id, calls)
		}
	}
	slices.Sort(srv.created)
	slices.Sort(srv.dropped)
	want := []string{"myapp_sk_t1", "myapp_sk_t2", "myapp_sk_t3"}
	if !slices.Equal(srv.created, want) || !slices.Equal(srv.dropped, want) {
		t.Errorf("created %v, dropped %v", srv.created, srv.dropped)
	}
	prompt, _ := os.ReadFile(filepath.Join(f.state, "prompt-T-1"))
	if !strings.Contains(string(prompt), "its own database, `myapp_sk_t1`") || !strings.Contains(string(prompt), "never start another database server") {
		t.Errorf("prompt:\n%s", prompt)
	}
	// The user's env file is untouched.
	if data, _ := os.ReadFile(filepath.Join(f.dir, ".env.local")); string(data) != "DATABASE_URL=postgres://app:pw@localhost:5432/myapp\n" {
		t.Errorf("user's env file changed:\n%s", data)
	}
}

func TestUnreachableDatabaseRunsOneAtATime(t *testing.T) {
	f := newFixture(t, threeTasks)
	f.withEnv(t, "DATABASE_URL=postgres://app@localhost:5432/myapp\n")
	useServer(t, &fakeServer{down: true})
	f.opts.Max = 4
	rep, err := Preview(context.Background(), f.opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Database == nil || rep.Database.PerTask || !strings.Contains(rep.Database.Why, "not reachable") {
		t.Fatalf("database report %+v", rep.Database)
	}
	if len(rep.Selection.Start) != 1 || !strings.Contains(rep.Selection.Waiting["T-2"], "share the project's database") {
		t.Fatalf("selection %+v", rep.Selection)
	}
	rep = f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	log := f.progress.String()
	if i, j := strings.Index(log, "T-2 About page: started"), strings.Index(log, "T-1 Contact page: merged"); i < j {
		t.Errorf("T-2 started while T-1 ran on the shared database:\n%s", log)
	}
	prompt, _ := os.ReadFile(filepath.Join(f.state, "prompt-T-1"))
	if !strings.Contains(string(prompt), "use the project's Postgres database `myapp` that is already running") {
		t.Errorf("prompt:\n%s", prompt)
	}
}

func TestRemoteDatabaseIsNeverTouched(t *testing.T) {
	f := newFixture(t, threeTasks)
	f.withEnv(t, "DATABASE_URL=postgres://app@db.example.com:5432/myapp\n")
	srv := &fakeServer{}
	useServer(t, srv)
	rep, err := Preview(context.Background(), f.opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Database == nil || rep.Database.PerTask || !strings.Contains(rep.Database.Why, "not on this computer") || len(rep.Selection.Start) != 1 {
		t.Fatalf("report %+v, selection %+v", rep.Database, rep.Selection)
	}
	if len(srv.created) > 0 {
		t.Errorf("created on a remote server: %v", srv.created)
	}
}

func TestKnownDatabaseWithoutConnectionRunsOneAtATime(t *testing.T) {
	f := newFixture(t, threeTasks)
	r := &runner{scopes: []detect.Workspace{{Facets: detect.Facets{"database": {"postgres"}}}}, report: &Report{}}
	r.repo.Root = f.dir
	r.planDatabase(context.Background())
	if r.dbSerial == "" || !strings.Contains(r.report.Database.Why, "could not find the Postgres connection") {
		t.Errorf("serial %q, report %+v", r.dbSerial, r.report.Database)
	}
	// No database at all: nothing changes.
	r = &runner{scopes: []detect.Workspace{{Facets: detect.Facets{"language": {"go"}}}}, report: &Report{}}
	r.repo.Root = f.dir
	r.planDatabase(context.Background())
	if r.dbSerial != "" || r.report.Database != nil {
		t.Errorf("serial %q, report %+v", r.dbSerial, r.report.Database)
	}
}

func TestSQLiteTasksGetACopy(t *testing.T) {
	f := newFixture(t, threeTasks)
	f.withEnv(t, "DATABASE_URL=\"file:./dev.db\"\n")
	if err := os.WriteFile(filepath.Join(f.dir, "dev.db"), []byte(sqliteHeader+"users"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(f.dir, ".gitignore"), []byte(".env*\ndev.db\n"), 0o600)
	f.git(t, "commit", "-qam", "ignore the database")
	rep := f.run(t)
	if s := statuses(rep); s["T-1"] != StatusMerged || s["T-2"] != StatusMerged {
		t.Fatalf("statuses %v\n%s", s, f.progress.String())
	}
	if rep.Database == nil || !rep.Database.PerTask {
		t.Errorf("database report %+v", rep.Database)
	}
	// Each task found its own copy where the URL leads, in its worktree.
	if calls := f.callLog(t); strings.Count(calls, "users") != 3 {
		t.Errorf("tasks did not get a copy:\n%s", calls)
	}
	if data, _ := os.ReadFile(filepath.Join(f.dir, "dev.db")); string(data) != sqliteHeader+"users" {
		t.Errorf("user's database changed: %q", data)
	}
}

// TestPostgresServer runs against a real, throwaway Postgres named by
// SENIORKIT_TEST_POSTGRES_URL (for example a container started for the
// test); it creates and drops only *_sk_* databases.
func TestPostgresServer(t *testing.T) {
	raw := os.Getenv("SENIORKIT_TEST_POSTGRES_URL")
	if raw == "" {
		t.Skip("SENIORKIT_TEST_POSTGRES_URL not set")
	}
	ctx := context.Background()
	src, ok := parseDBURL(raw)
	if !ok || !src.local() {
		t.Fatalf("not a local Postgres URL: %q", raw)
	}
	srv := pgServer{src}
	if err := srv.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	name := taskDBName(src.Name, "T-1")
	t.Cleanup(func() { _ = srv.Drop(ctx, name) })
	// Nobody is connected to the project's database: a copy.
	copied, err := srv.Create(ctx, name, src.Name)
	if err != nil || !copied {
		t.Fatalf("create: copied %v, %v", copied, err)
	}
	if _, err := srv.Create(ctx, name, src.Name); !errors.Is(err, errExists) {
		t.Errorf("second create: %v", err)
	}
	if err := srv.Drop(ctx, name); err != nil {
		t.Fatal(err)
	}
	// The user's app is connected: an empty database instead.
	conn, err := pgx.Connect(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	copied, err = srv.Create(ctx, name, src.Name)
	if err != nil || copied {
		t.Fatalf("create while in use: copied %v, %v", copied, err)
	}
	// A dev server the task left running does not stop the drop.
	left, err := pgx.Connect(ctx, strings.Replace(raw, "/"+src.Name, "/"+name, 1))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = left.Close(ctx) }()
	if err := srv.Drop(ctx, name); err != nil {
		t.Fatalf("drop with a connection open: %v", err)
	}
}

// TestMySQLServer runs against a real, throwaway MySQL named by
// SENIORKIT_TEST_MYSQL_URL; it creates and drops only *_sk_* databases.
func TestMySQLServer(t *testing.T) {
	raw := os.Getenv("SENIORKIT_TEST_MYSQL_URL")
	if raw == "" {
		t.Skip("SENIORKIT_TEST_MYSQL_URL not set")
	}
	ctx := context.Background()
	src, ok := parseDBURL(raw)
	if !ok || !src.local() {
		t.Fatalf("not a local MySQL URL: %q", raw)
	}
	srv := mysqlServer{src}
	if err := srv.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	name := taskDBName(src.Name, "T-1")
	t.Cleanup(func() { _ = srv.Drop(ctx, name) })
	if copied, err := srv.Create(ctx, name, src.Name); err != nil || copied {
		t.Fatalf("create: copied %v, %v", copied, err)
	}
	if _, err := srv.Create(ctx, name, src.Name); !errors.Is(err, errExists) {
		t.Errorf("second create: %v", err)
	}
	if err := srv.Drop(ctx, name); err != nil {
		t.Fatal(err)
	}
}

// An env file can come with a cloned repository: a SQLite path to a file
// outside the project, through a symlink, or to a file that is not a
// database is never copied into a task's folder.
func TestSQLiteCopyStaysInsideTheProject(t *testing.T) {
	home := t.TempDir()
	key := filepath.Join(home, "id_ed25519")
	_ = os.WriteFile(key, []byte("PRIVATE KEY"), 0o600)
	root, wt := t.TempDir(), t.TempDir()
	_ = os.Symlink(key, filepath.Join(root, "link.db"))
	_ = os.WriteFile(filepath.Join(root, "notes.db"), []byte("not a database"), 0o600)
	_ = os.WriteFile(filepath.Join(root, "good.db"), []byte(sqliteHeader+"data"), 0o600)
	for name, want := range map[string]bool{
		key: false, "../" + filepath.Base(home) + "/id_ed25519": false,
		"./link.db": false, "./notes.db": false, "./good.db": true,
	} {
		db, err := copySQLite(dbSource{Engine: dbSQLite, Name: name, Dir: "."}, wt, root)
		if (err == nil) != want {
			t.Errorf("%s: err %v, want copied %v", name, err, want)
		}
		if err == nil && !db.Copied {
			t.Errorf("%s: not copied", name)
		}
	}
	filepath.WalkDir(wt, func(p string, d os.DirEntry, _ error) error { //nolint:errcheck // test walk
		if data, _ := os.ReadFile(p); d != nil && !d.IsDir() && strings.Contains(string(data), "PRIVATE KEY") {
			t.Errorf("the key was copied to %s", p)
		}
		return nil
	})
}
