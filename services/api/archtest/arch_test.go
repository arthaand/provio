// Package archtest holds architecture fitness functions (architecture review
// R9): dependency rules, SQL ownership and size limits, checked on every
// `go test ./...`. Existing debt is listed in baselines; a new violation fails,
// and a baseline entry that disappears is reported so the list only shrinks.
//
// Print the current measurements with: ARCHTEST_PRINT=1 go test ./archtest -run . -v
package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const modulePath = "PROVIO/api/"

// --- baselines (existing debt; only ever shrink these) -----------------------

// application packages still importing infrastructure directly. Empty since
// round 6: every marketplace is behind a gateway port (review R1).
var appInfraBaseline = map[string]bool{}

// Packages allowed to talk to PostgreSQL directly. Style-B modules are listed
// as debt (review R3); new business packages must go through a repository.
var pgxBaseline = map[string]bool{
	"internal/infrastructure/persistence/postgres": true,
	"internal/infrastructure/persistence/migrate":  true,
	"internal/infrastructure/runtimeguard":         true,
	// composition root: wires the pool into stores, never runs SQL itself
	"internal/workers":   true,
	"internal/bootstrap": true,
	// debt: modules with inline SQL
	"internal/affiliate": true, "internal/backoffice": true, "internal/commerce": true,
	"internal/demand": true, "internal/finance": true, "internal/growth": true,
	"internal/insight": true, "internal/insight/repository": true, "internal/notifications": true,
	"internal/pushnotify": true, "internal/rag": true, "internal/reports": true,
}

// References to another bounded context's schema in SQL text, per module
// (review R3). Cap = current count; reduce it as facades replace the queries.
var crossSchemaBaseline = map[string]int{
	"commerce":   19,
	"demand":     82,
	"finance":    146,
	"growth":     211,
	"insight":    135,
	"reports":    53,
	"backoffice": 27,
	"pushnotify": 4,
	"affiliate":  7,
}

// own lists what each module owns, as "schema." (the whole schema) or
// "schema.table_prefix" (tables a module keeps in a shared schema).
var own = map[string][]string{
	"commerce":   {"commerce."},
	"demand":     {"inventory.demand_"},
	"finance":    {"finance."},
	"growth":     {"growth."},
	"insight":    {"insight."},
	"reports":    {"identity.business_report"},
	"backoffice": {"backoffice.", "subscribe."},
	"pushnotify": {"identity.push_", "identity.webpush_"},
	"affiliate":  {"affiliate."},
}

// Files already over the size limit. New files must stay under it.
const maxLines = 1000

var largeFileBaseline = map[string]bool{
	"internal/insight/product_trend.go": true,
	"internal/finance/module.go":        true, "internal/growth/approval_execution.go": true,
	"internal/insight/comparison_query.go": true, "internal/insight/repository/profitos_repo.go": true,
	"internal/infrastructure/persistence/postgres/purchasing.go": true, "internal/finance/asset_management.go": true,
	"internal/growth/sales_analysis.go": true, "internal/application/synchub/engine.go": true,
	"internal/finance/cash_flow.go": true, "internal/affiliate/module.go": true,
	"internal/infrastructure/persistence/postgres/synchub_store.go": true, "internal/growth/review_tasks.go": true,
	"internal/finance/financial_overview.go": true, "internal/demand/module.go": true,
	"internal/infrastructure/persistence/postgres/shopee_integration.go": true, "internal/interfaces/http/finance_handlers.go": true,
	"internal/demand/forecast_inventory_service.go": true, "internal/interfaces/http/backoffice_handlers.go": true,
	"internal/growth/promotion_run.go": true, "internal/growth/promotion.go": true,
	"internal/finance/liability_management.go": true, "internal/interfaces/http/auth_handlers.go": true,
}

// --- helpers -----------------------------------------------------------------

type goFile struct {
	pkg     string // e.g. internal/application/synchub
	path    string // e.g. internal/application/synchub/engine.go
	imports []string
	src     string
	lines   int
}

func loadFiles(t *testing.T) []goFile {
	t.Helper()
	root := ".."
	var out []goFile
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, src, parser.ImportsOnly)
		if err != nil {
			return err
		}
		var imps []string
		for _, im := range f.Imports {
			v, _ := strconv.Unquote(im.Path.Value)
			imps = append(imps, v)
		}
		out = append(out, goFile{pkg: filepath.ToSlash(filepath.Dir(rel)), path: rel, imports: imps,
			src: string(src), lines: strings.Count(string(src), "\n") + 1})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func layer(pkg string) string {
	parts := strings.Split(strings.TrimPrefix(pkg, "internal/"), "/")
	return parts[0]
}

func internalImport(imp string) (string, bool) {
	if strings.HasPrefix(imp, modulePath+"internal/") {
		return strings.TrimPrefix(imp, modulePath), true
	}
	return "", false
}

func printing() bool { return os.Getenv("ARCHTEST_PRINT") == "1" }

// --- rules -------------------------------------------------------------------

// The domain layer depends on nothing but the standard library and itself.
func TestDomainIsIndependent(t *testing.T) {
	for _, f := range loadFiles(t) {
		if layer(f.pkg) != "domain" {
			continue
		}
		for _, imp := range f.imports {
			if in, ok := internalImport(imp); ok && layer(in) != "domain" {
				t.Errorf("%s imports %s (domain must not depend on outer layers)", f.path, in)
			}
			if strings.Contains(imp, ".") && strings.Contains(strings.Split(imp, "/")[0], ".") {
				t.Errorf("%s imports third-party %s (domain must stay pure)", f.path, imp)
			}
		}
	}
}

// The application layer reaches infrastructure only through ports.
func TestApplicationDoesNotImportInfrastructure(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range loadFiles(t) {
		if layer(f.pkg) != "application" {
			continue
		}
		for _, imp := range f.imports {
			in, ok := internalImport(imp)
			if !ok || (layer(in) != "infrastructure" && layer(in) != "interfaces") {
				continue
			}
			key := f.pkg + " -> " + in
			seen[key] = true
			if !appInfraBaseline[key] {
				t.Errorf("new dependency %s (%s): define a port in the application layer and implement it in infrastructure", key, f.path)
			}
		}
	}
	for key := range appInfraBaseline {
		if !seen[key] {
			t.Logf("baseline entry no longer needed, remove it: %s", key)
		}
	}
}

// Only persistence (and listed legacy modules) may use the database driver.
func TestDatabaseAccessStaysInPersistence(t *testing.T) {
	for _, f := range loadFiles(t) {
		for _, imp := range f.imports {
			if strings.HasPrefix(imp, "github.com/jackc/pgx") && !pgxBaseline[f.pkg] {
				t.Errorf("%s imports %s: add a repository in infrastructure/persistence instead", f.path, imp)
			}
		}
	}
}

// HTTP handlers do not run SQL.
func TestHandlersDoNotRunSQL(t *testing.T) {
	sqlCall := regexp.MustCompile(`\.Pool\(\)\.(Query|QueryRow|Exec)\(`)
	allowed := map[string]bool{"internal/interfaces/http/ai_chat.go": true} // debt: move to rag repository
	for _, f := range loadFiles(t) {
		if f.pkg == "internal/interfaces/http" && sqlCall.MatchString(f.src) && !allowed[f.path] {
			t.Errorf("%s runs SQL in a handler", f.path)
		}
	}
}

var schemaRef = regexp.MustCompile(`\b(identity|inventory|commerce|procure|insight|finance|growth|backoffice|subscribe|affiliate)\.[a-z_]+`)

// Modules do not add new reads of other contexts' tables (ratchet).
func TestCrossSchemaSQLDoesNotGrow(t *testing.T) {
	counts := map[string]int{}
	for _, f := range loadFiles(t) {
		mod := layer(f.pkg)
		owned, tracked := own[mod]
		if !tracked {
			continue
		}
		for _, ref := range schemaRef.FindAllString(f.src, -1) {
			isOwn := false
			for _, o := range owned {
				if strings.HasPrefix(ref, o) {
					isOwn = true
				}
			}
			if !isOwn {
				counts[mod]++
			}
		}
	}
	mods := make([]string, 0, len(own))
	for m := range own {
		mods = append(mods, m)
	}
	sort.Strings(mods)
	for _, m := range mods {
		if printing() {
			t.Logf("cross-schema %s = %d (baseline %d)", m, counts[m], crossSchemaBaseline[m])
		}
		if counts[m] > crossSchemaBaseline[m] {
			t.Errorf("module %s references other contexts' tables %d times (baseline %d): use the owning module's facade or a published read model",
				m, counts[m], crossSchemaBaseline[m])
		} else if counts[m] < crossSchemaBaseline[m] {
			t.Logf("module %s dropped to %d cross-schema references: lower its baseline", m, counts[m])
		}
	}
}

// New files stay under the size limit.
func TestFileSize(t *testing.T) {
	for _, f := range loadFiles(t) {
		if f.lines > maxLines && !largeFileBaseline[f.path] {
			t.Errorf("%s has %d lines (limit %d): split it by responsibility", f.path, f.lines, maxLines)
		}
	}
}

// maxPortMethods bounds port interfaces (review R2): bigger interfaces are
// split into role interfaces and composed by embedding.
const maxPortMethods = 15

// Port interfaces in application and ports stay small.
func TestPortInterfacesStaySmall(t *testing.T) {
	for _, f := range loadFiles(t) {
		if l := layer(f.pkg); l != "application" && l != "ports" {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f.path, f.src, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			ts, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			it, ok := ts.Type.(*ast.InterfaceType)
			if !ok {
				return true
			}
			methods := 0
			for _, m := range it.Methods.List {
				if len(m.Names) > 0 { // embedded interfaces do not count
					methods++
				}
			}
			if methods > maxPortMethods {
				t.Errorf("%s: interface %s has %d methods (limit %d): split it into role interfaces", f.path, ts.Name.Name, methods, maxPortMethods)
			}
			return true
		})
	}
}

// Module (style B) imports of concrete infrastructure. Empty since round 7:
// Backoffice pays through backoffice.PaymentGateway, Growth uses the Shopee
// types of channelintegration.
var moduleInfraBaseline = map[string]bool{}

// composition packages may wire concrete adapters.
var compositionLayers = map[string]bool{"workers": true, "bootstrap": true}

// Business modules reach infrastructure only through ports they define.
func TestModulesUseInfrastructureThroughPorts(t *testing.T) {
	core := map[string]bool{"domain": true, "application": true, "infrastructure": true, "interfaces": true, "ports": true, "contracts": true}
	seen := map[string]bool{}
	for _, f := range loadFiles(t) {
		l := layer(f.pkg)
		if core[l] || compositionLayers[l] {
			continue
		}
		for _, imp := range f.imports {
			in, ok := internalImport(imp)
			if !ok || layer(in) != "infrastructure" {
				continue
			}
			key := "internal/" + l + " -> " + in
			seen[key] = true
			if !moduleInfraBaseline[key] {
				t.Errorf("%s imports %s: define a port in the module and inject the adapter from the composition root", f.path, in)
			}
		}
	}
	for key := range moduleInfraBaseline {
		if !seen[key] {
			t.Logf("baseline entry no longer needed, remove it: %s", key)
		}
	}
}

// Published contracts depend on nothing but the standard library and domain.
func TestContractsArePure(t *testing.T) {
	for _, f := range loadFiles(t) {
		if layer(f.pkg) != "contracts" {
			continue
		}
		for _, imp := range f.imports {
			if in, ok := internalImport(imp); ok && layer(in) != "domain" {
				t.Errorf("%s imports %s: contracts may only use the domain layer", f.path, in)
			}
			if strings.Contains(strings.Split(imp, "/")[0], ".") {
				t.Errorf("%s imports third-party %s", f.path, imp)
			}
		}
	}
}

// outboundHTTP matches code that calls another system over HTTP.
var outboundHTTP = regexp.MustCompile(`http\.NewRequest|http\.Client\{|http\.DefaultClient|http\.(Get|Post|PostForm|Head)\(`)

// Every external system (marketplaces, payment, AI, Web Push) sits behind a
// port: only infrastructure adapters call out over HTTP (review R1, ports &
// adapters). Handlers, modules and application services reach them through
// interfaces they own.
func TestOutboundHTTPStaysInInfrastructure(t *testing.T) {
	for _, f := range loadFiles(t) {
		if layer(f.pkg) == "infrastructure" {
			continue
		}
		if loc := outboundHTTP.FindStringIndex(f.src); loc != nil {
			line := strings.Count(f.src[:loc[0]], "\n") + 1
			t.Errorf("%s:%d calls out over HTTP: move it into an infrastructure adapter behind a port", f.path, line)
		}
	}
}

// maxTypeMethods bounds the methods of one type (review R2, service size).
const maxTypeMethods = 30

// Types over the limit, with their method count today. A count may only go
// down; split these by responsibility like channelintegration.Service
// (round 7: facade + one part per channel).
var largeTypeBaseline = map[string]int{
	"internal/backoffice.Module": 82, "internal/growth.Module": 81, "internal/finance.Module": 77,
	"internal/interfaces/http.backofficeHandlers": 65, "internal/interfaces/http.financeHandlers": 59,
	"internal/infrastructure/providers/shopee.Client":                      57,
	"internal/infrastructure/persistence/postgres.ChannelIntegrationStore": 52,
	"internal/infrastructure/persistence/postgres.SyncHubStore":            48,
	"internal/interfaces/http.shopeeHandlers":                              47, "internal/application/synchub.Service": 44,
	"internal/application/identity.Service": 44, "internal/interfaces/http.growthHandlers": 39,
	"internal/insight.Module": 39, "internal/affiliate.Module": 36, "internal/infrastructure/memory.Store": 34,
	"internal/infrastructure/persistence/postgres.IdentityStore": 31,
}

func TestTypesStaySmall(t *testing.T) {
	counts := map[string]int{}
	for _, f := range loadFiles(t) {
		file, err := parser.ParseFile(token.NewFileSet(), f.path, f.src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || len(fd.Recv.List) == 0 {
				continue
			}
			typ := fd.Recv.List[0].Type
			if star, ok := typ.(*ast.StarExpr); ok {
				typ = star.X
			}
			if id, ok := typ.(*ast.Ident); ok {
				counts[f.pkg+"."+id.Name]++
			}
		}
	}
	for name, n := range counts {
		limit, known := largeTypeBaseline[name]
		switch {
		case known && n > limit:
			t.Errorf("%s grew to %d methods (baseline %d): split it instead", name, n, limit)
		case !known && n > maxTypeMethods:
			t.Errorf("%s has %d methods (limit %d): split it by responsibility", name, n, maxTypeMethods)
		}
	}
	for name, limit := range largeTypeBaseline {
		if n := counts[name]; n < limit {
			t.Logf("%s is down to %d methods: lower largeTypeBaseline (%d)", name, n, limit)
		}
	}
}

// moduleOf names the module a package belongs to for the module graph: a
// business module (internal/<module>/...) or an application service
// (internal/application/<service>/...). Layers, contracts and composition
// packages are not modules.
func moduleOf(pkg string) string {
	parts := strings.Split(strings.TrimPrefix(pkg, "internal/"), "/")
	switch parts[0] {
	case "infrastructure", "interfaces", "ports", "domain", "contracts", "bootstrap", "workers", "health":
		return ""
	case "application":
		if len(parts) < 2 || parts[1] == "apperr" { // apperr: the shared error kernel
			return ""
		}
		return "application/" + parts[1]
	}
	return parts[0]
}

// Direct module-to-module dependencies that exist today (review R3, module
// API). New ones go through contracts/* or events; this list only shrinks.
var moduleEdgeBaseline = map[string]bool{
	"application/reconciliation -> application/approval":        true,
	"application/reconciliation -> application/inventory":       true,
	"application/reconciliation -> application/synchronization": true,
	"application/stockadjustment -> application/approval":       true,
	"application/stockopname -> application/approval":           true,
	"application/synchronization -> application/inventory":      true,
	"finance -> insight":                        true,
	"growth -> application/channelintegration":  true,
	"insight -> application/channelintegration": true,
	"pushnotify -> finance":                     true,
	"reports -> commerce":                       true,
	"reports -> finance":                        true,
	"reports -> insight":                        true,
}

// The module graph stays acyclic, and no module gains a direct dependency
// on another module (Modular · module API).
func TestModuleGraphIsAcyclic(t *testing.T) {
	graph := map[string]map[string]bool{}
	for _, f := range loadFiles(t) {
		from := moduleOf(f.pkg)
		if from == "" {
			continue
		}
		if graph[from] == nil {
			graph[from] = map[string]bool{}
		}
		for _, imp := range f.imports {
			if !strings.HasPrefix(imp, modulePath+"internal/") {
				continue
			}
			to := moduleOf(strings.TrimPrefix(imp, modulePath))
			if to == "" || to == from {
				continue
			}
			graph[from][to] = true
			if edge := from + " -> " + to; !moduleEdgeBaseline[edge] {
				t.Errorf("new module dependency %s: use contracts/%s or an event", edge, strings.TrimPrefix(to, "application/"))
			}
		}
	}
	for edge := range moduleEdgeBaseline {
		parts := strings.SplitN(edge, " -> ", 2)
		if !graph[parts[0]][parts[1]] {
			t.Logf("module dependency %s is gone: remove it from moduleEdgeBaseline", edge)
		}
	}
	// Depth-first search for a cycle.
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var path []string
	var visit func(m string)
	visit = func(m string) {
		state[m] = visiting
		path = append(path, m)
		for next := range graph[m] {
			switch state[next] {
			case visiting:
				t.Errorf("module cycle: %s -> %s", strings.Join(path, " -> "), next)
			case 0:
				visit(next)
			}
		}
		path = path[:len(path)-1]
		state[m] = done
	}
	mods := make([]string, 0, len(graph))
	for m := range graph {
		mods = append(mods, m)
	}
	sort.Strings(mods)
	for _, m := range mods {
		if state[m] == 0 {
			visit(m)
		}
	}
}

// runtimeDDL matches schema changes in Go source or in the SQL files it embeds.
var runtimeDDL = regexp.MustCompile(`(?i)\b(CREATE\s+(TABLE|UNIQUE\s+INDEX|INDEX|SCHEMA|OR\s+REPLACE\s+FUNCTION|TRIGGER|EXTENSION)|ALTER\s+TABLE|DROP\s+(TABLE|INDEX|TRIGGER))\b`)

var embedDirective = regexp.MustCompile(`//go:embed ([^\n]+)`)

// The only file allowed to change the schema at runtime: monthly
// inventory_ledger partitions are created ahead of time. Migrations own the
// rest of the schema (0085 holds everything startup used to create).
var runtimeDDLBaseline = map[string]bool{
	"internal/infrastructure/persistence/postgres/ledger_partitions.go": true,
}

// Schema changes belong in migrations/ (review: composition root, no runtime
// DDL). A new file that creates or alters tables at runtime fails here.
func TestRuntimeDDLDoesNotGrow(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range loadFiles(t) {
		if strings.HasPrefix(f.pkg, "internal/infrastructure/persistence/migrate") {
			continue
		}
		found := runtimeDDL.MatchString(f.src)
		for _, m := range embedDirective.FindAllStringSubmatch(f.src, -1) {
			for _, name := range strings.Fields(m[1]) {
				if !strings.HasSuffix(name, ".sql") {
					continue
				}
				body, err := os.ReadFile(filepath.Join("..", filepath.Dir(f.path), name))
				if err == nil && runtimeDDL.Match(body) {
					found = true
				}
			}
		}
		if !found {
			continue
		}
		seen[f.path] = true
		if !runtimeDDLBaseline[f.path] {
			t.Errorf("%s changes the schema at runtime: add a migration in migrations/ instead", f.path)
		}
	}
	for path := range runtimeDDLBaseline {
		if !seen[path] {
			t.Logf("%s no longer changes the schema: remove it from runtimeDDLBaseline", path)
		}
	}
}

// maxMainLines bounds a binary's main.go: it reads configuration and calls
// internal/bootstrap, which builds the parts both binaries share.
const maxMainLines = 200

// The composition root stays thin (review: composition root).
func TestMainsStaySmall(t *testing.T) {
	for _, path := range []string{"../cmd/api/main.go", "../cmd/worker/main.go"} {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(src), "\n") + 1; n > maxMainLines {
			t.Errorf("%s has %d lines (limit %d): move the wiring into internal/bootstrap", strings.TrimPrefix(path, "../"), n, maxMainLines)
		}
	}
}

// advisoryLockKey matches the advisory lock keys of the background jobs
// (884xxx) declared as constants.
var advisoryLockKey = regexp.MustCompile(`(?m)^\s*(?:const\s+)?(\w+)\s+(?:int64\s+)?=\s+(884\d{3})\b`)

// Two schedulers on one key skip each other's runs (reports and data
// retention shared 884210 until round 11).
func TestAdvisoryLockKeysAreUnique(t *testing.T) {
	owner := map[string]string{}
	for _, f := range loadFiles(t) {
		for _, m := range advisoryLockKey.FindAllStringSubmatch(f.src, -1) {
			name := f.path + ":" + m[1]
			if prev, ok := owner[m[2]]; ok {
				t.Errorf("advisory lock key %s is used by %s and %s", m[2], prev, name)
				continue
			}
			owner[m[2]] = name
		}
	}
	if len(owner) == 0 {
		t.Fatal("no advisory lock keys found: the pattern no longer matches the code")
	}
}

// Routes are registered per module (router_*.go and the handler files);
// router.go only builds the shared guards and calls each module's registrar,
// so adding a module's routes never grows one central function (round 14).
func TestRoutesAreRegisteredPerModule(t *testing.T) {
	src, err := os.ReadFile("../internal/interfaces/http/router.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	if n := strings.Count(s, "mux.Handle(") + strings.Count(s, "mux.HandleFunc(") - 1; n > 0 { // GET /healthz
		t.Errorf("router.go registers %d routes itself: move them to the module's registrar (router_*.go)", n)
	}
	start := strings.Index(s, "func NewRouter(")
	if start < 0 {
		t.Fatal("NewRouter not found")
	}
	end := strings.Index(s[start:], "\n}\n")
	if n := strings.Count(s[start:start+end], "\n"); n > 25 {
		t.Errorf("NewRouter has %d lines (limit 25): register routes in a module registrar", n)
	}
}
