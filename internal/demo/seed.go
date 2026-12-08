// Package demo generates the deterministic notes and demo databases.
package demo

import (
	"database/sql"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"time"

	"github.com/DZiniar/console/content"

	_ "modernc.org/sqlite"
)

// Database names exposed by the seeded demo set.
const (
	Commerce   = "commerce"
	Support    = "support"
	Recruiting = "recruiting"
)

// Databases lists the demo databases in display order.
var Databases = []string{Commerce, Support, Recruiting}

// Report summarises one seed run.
type Report struct {
	DemoDir    string
	ContentDir string
	Documents  int
	Orders     int
	Tickets    int
	Candidates int
}

// FilePath returns the path of a demo database inside dir.
func FilePath(dir, name string) string { return filepath.Join(dir, name+".db") }

// Seed writes the embedded notes and rebuilds all three demo databases.
func Seed(demoDir, contentDir string) (Report, error) {
	report := Report{DemoDir: demoDir, ContentDir: contentDir}
	if err := os.MkdirAll(demoDir, 0o755); err != nil {
		return report, fmt.Errorf("create demo directory: %w", err)
	}
	if err := os.MkdirAll(contentDir, 0o755); err != nil {
		return report, fmt.Errorf("create content directory: %w", err)
	}

	for _, name := range content.Names {
		body, err := content.FS.ReadFile(name)
		if err != nil {
			return report, fmt.Errorf("read embedded %s: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(contentDir, name), body, 0o644); err != nil {
			return report, fmt.Errorf("write %s: %w", name, err)
		}
		report.Documents++
	}

	var err error
	if report.Orders, err = seedCommerce(FilePath(demoDir, Commerce)); err != nil {
		return report, err
	}
	if report.Tickets, err = seedSupport(FilePath(demoDir, Support)); err != nil {
		return report, err
	}
	if report.Candidates, err = seedRecruiting(FilePath(demoDir, Recruiting)); err != nil {
		return report, err
	}
	return report, nil
}

func seedCommerce(path string) (int, error) {
	db, err := freshDB(path, `
CREATE TABLE orders (
    id          INTEGER PRIMARY KEY,
    created_at  TEXT NOT NULL,
    region      TEXT NOT NULL,
    product     TEXT NOT NULL,
    channel     TEXT NOT NULL,
    units       INTEGER NOT NULL,
    total_cents INTEGER NOT NULL,
    status      TEXT NOT NULL,
    customer    TEXT NOT NULL
);
CREATE INDEX idx_orders_region ON orders(region);
CREATE INDEX idx_orders_product ON orders(product);
CREATE INDEX idx_orders_created ON orders(created_at);
`)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	regions := []string{"EMEA", "AMER", "APAC", "LATAM"}
	products := []string{"Starter", "Growth", "Scale", "Enterprise"}
	prices := map[string]int{"Starter": 4900, "Growth": 12900, "Scale": 24900, "Enterprise": 49000}
	channels := []string{"direct", "partner", "self-serve"}
	statuses := []string{"paid", "paid", "paid", "paid", "paid", "paid", "paid", "pending", "pending", "refunded"}
	prefixes := []string{"North", "Blue", "Vertex", "Harbor", "Lumen", "Cedar", "Atlas", "Orbit"}
	suffixes := []string{"Labs", "Works", "Group", "Systems", "Co", "Partners"}
	rng := rand.New(rand.NewSource(1101))
	base := time.Date(2025, 7, 1, 9, 0, 0, 0, time.UTC)

	tx, err := db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin commerce seed: %w", err)
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO orders
		(id, created_at, region, product, channel, units, total_cents, status, customer)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, fmt.Errorf("prepare commerce seed: %w", err)
	}
	defer stmt.Close()

	for i := 1; i <= 64; i++ {
		product := products[rng.Intn(len(products))]
		units := 1 + rng.Intn(40)
		created := base.AddDate(0, 0, rng.Intn(120)).Format("2006-01-02")
		customer := prefixes[rng.Intn(len(prefixes))] + " " + suffixes[rng.Intn(len(suffixes))]
		status := statuses[rng.Intn(len(statuses))]
		if _, err := stmt.Exec(i, created,
			regions[rng.Intn(len(regions))], product,
			channels[rng.Intn(len(channels))], units,
			units*prices[product], status, customer,
		); err != nil {
			return 0, fmt.Errorf("insert order %d: %w", i, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit commerce seed: %w", err)
	}
	return countRows(db, "orders")
}

func seedSupport(path string) (int, error) {
	db, err := freshDB(path, `
CREATE TABLE tickets (
    id                     INTEGER PRIMARY KEY,
    created_at             TEXT NOT NULL,
    team                   TEXT NOT NULL,
    priority               TEXT NOT NULL,
    first_response_minutes INTEGER NOT NULL,
    resolution_minutes     INTEGER NOT NULL,
    status                 TEXT NOT NULL,
    subject                TEXT NOT NULL
);
CREATE INDEX idx_tickets_team ON tickets(team);
CREATE INDEX idx_tickets_priority ON tickets(priority);
CREATE INDEX idx_tickets_created ON tickets(created_at);
`)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	teams := []string{"Billing", "Platform", "Onboarding", "Integrations"}
	priorities := []string{"low", "normal", "normal", "normal", "high", "high", "urgent"}
	statuses := []string{"solved", "solved", "solved", "solved", "solved", "solved", "solved", "open", "open", "waiting"}
	subjects := []string{
		"Card declined during renewal",
		"Webhook retries are delayed",
		"Seat count looks wrong",
		"SSO login loop for a new user",
		"Export job stuck in queue",
		"API rate limit question",
		"Imported contacts are missing",
		"Password reset email not arriving",
		"Billing address cannot be changed",
		"Integration token expired",
		"Slow dashboard after import",
		"Trial extension request",
	}
	firstBase := map[string]int{"low": 240, "normal": 120, "high": 45, "urgent": 12}
	resolveBase := map[string]int{"low": 2880, "normal": 1440, "high": 480, "urgent": 120}
	rng := rand.New(rand.NewSource(2202))
	base := time.Date(2025, 7, 1, 8, 0, 0, 0, time.UTC)

	tx, err := db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin support seed: %w", err)
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO tickets
		(id, created_at, team, priority, first_response_minutes, resolution_minutes, status, subject)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, fmt.Errorf("prepare support seed: %w", err)
	}
	defer stmt.Close()

	for i := 1; i <= 48; i++ {
		priority := priorities[rng.Intn(len(priorities))]
		created := base.AddDate(0, 0, rng.Intn(120)).Format("2006-01-02")
		first := firstBase[priority] + rng.Intn(31)
		resolution := resolveBase[priority] + rng.Intn(601)
		if _, err := stmt.Exec(1000+i, created,
			teams[rng.Intn(len(teams))], priority, first, resolution,
			statuses[rng.Intn(len(statuses))], subjects[rng.Intn(len(subjects))],
		); err != nil {
			return 0, fmt.Errorf("insert ticket %d: %w", i, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit support seed: %w", err)
	}
	return countRows(db, "tickets")
}

func seedRecruiting(path string) (int, error) {
	db, err := freshDB(path, `
CREATE TABLE candidates (
    id               INTEGER PRIMARY KEY,
    name             TEXT NOT NULL,
    role             TEXT NOT NULL,
    source           TEXT NOT NULL,
    stage            TEXT NOT NULL,
    applied_at       TEXT NOT NULL,
    years_experience INTEGER NOT NULL
);
CREATE INDEX idx_candidates_source ON candidates(source);
CREATE INDEX idx_candidates_stage ON candidates(stage);
CREATE INDEX idx_candidates_role ON candidates(role);
`)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	firstNames := []string{"Ada", "Bram", "Chidi", "Dalia", "Emil", "Farah", "Goran", "Hana", "Iris", "Jonas", "Kira", "Luis", "Maya", "Nils", "Oona", "Pavel", "Rhea", "Sami", "Tara", "Umar"}
	lastNames := []string{"Achterberg", "Bello", "Costa", "Dvorak", "Eriksen", "Fischer", "Gupta", "Haddad", "Ibrahim", "Jansen", "Kowalski", "Lindqvist", "Moreau", "Novak", "Okafor", "Petrov", "Quinn", "Russo", "Silva", "Tran"}
	roles := []string{"Backend Engineer", "Data Analyst", "Product Designer", "Support Engineer", "Product Manager"}
	sources := []string{"referral", "referral", "referral", "careers", "careers", "careers", "careers", "agency", "agency", "event", "outbound"}
	stages := []string{"applied", "applied", "screen", "screen", "interview", "interview", "interview", "offer", "hired", "rejected", "rejected"}
	rng := rand.New(rand.NewSource(3303))
	base := time.Date(2025, 7, 1, 10, 0, 0, 0, time.UTC)

	tx, err := db.Begin()
	if err != nil {
		return 0, fmt.Errorf("begin recruiting seed: %w", err)
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO candidates
		(id, name, role, source, stage, applied_at, years_experience)
		VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return 0, fmt.Errorf("prepare recruiting seed: %w", err)
	}
	defer stmt.Close()

	for i := 1; i <= 40; i++ {
		name := firstNames[(i-1)%len(firstNames)] + " " + lastNames[(i*7)%len(lastNames)]
		applied := base.AddDate(0, 0, rng.Intn(120)).Format("2006-01-02")
		if _, err := stmt.Exec(i, name,
			roles[rng.Intn(len(roles))], sources[rng.Intn(len(sources))],
			stages[rng.Intn(len(stages))], applied, 1+rng.Intn(15),
		); err != nil {
			return 0, fmt.Errorf("insert candidate %d: %w", i, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit recruiting seed: %w", err)
	}
	return countRows(db, "candidates")
}

func freshDB(path, schema string) (*sql.DB, error) {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.Remove(path + suffix); err != nil && !os.IsNotExist(err) {
			return nil, fmt.Errorf("reset %s: %w", path, err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("create schema in %s: %w", filepath.Base(path), err)
	}
	return db, nil
}

func countRows(db *sql.DB, table string) (int, error) {
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		return 0, fmt.Errorf("count %s: %w", table, err)
	}
	return n, nil
}
