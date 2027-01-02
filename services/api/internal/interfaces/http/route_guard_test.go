package httpapi

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Route guard (security architecture): every route must pass authentication AND an authorization layer
// (module of the Seller's plan/role, permission, owner-only, or the backoffice/affiliate session), unless
// it is deliberately listed below. A new route without a guard fails this test, so opening an endpoint
// to everyone (or to every signed-in member) is always a reviewed decision.

// Public on purpose: sign-in flows, OAuth callbacks (state-checked), signed webhooks, health, captcha.
var publicRoutes = map[string]bool{
	"GET /healthz":                                 true,
	"GET /api/v1/auth/captcha":                     true,
	"GET /api/v1/auth/encryption-key":              true,
	"GET /api/v1/auth/providers":                   true,
	"GET /api/v1/auth/google/start":                true,
	"GET /api/v1/auth/google/callback":             true,
	"GET /api/v1/affiliate/auth/google/start":      true,
	"GET /api/v1/auth/invitations/inspect":         true,
	"GET /api/v1/auth/password/reset/inspect":      true,
	"POST /api/v1/auth/login":                      true,
	"POST /api/v1/auth/login/verify-otp":           true,
	"POST /api/v1/auth/login/resend-otp":           true,
	"POST /api/v1/auth/logout":                     true,
	"POST /api/v1/auth/forgot-password":            true,
	"POST /api/v1/auth/password/forgot":            true,
	"POST /api/v1/auth/password/reset":             true,
	"POST /api/v1/auth/reset-password":             true,
	"POST /api/v1/auth/invitations/accept":         true,
	"POST /api/v1/auth/change-password":            true, // checks the session inside (encrypted payload)
	"PUT /api/v1/auth/change-password":             true, // same handler
	"POST /api/v1/auth/switch-merchant":            true, // checks the session inside
	"POST /api/v1/auth/switch-seller":              true, // alias
	"GET /api/v1/integrations/shopee/callback":     true,
	"GET /api/v1/integrations/shopify/callback":    true,
	"GET /api/v1/integrations/tiktok/callback":     true,
	"POST /api/v1/webhooks/shopee":                 true, // HMAC verified
	"POST /api/v1/webhooks/shopify":                true, // HMAC verified
	"POST /api/v1/payments/midtrans/notification":  true, // signature + status re-check
	"POST /api/v1/analytics/pageview":              true, // anonymous page view of the public site, rate limited, no data returned
	"POST /api/v1/analytics/crawl":                 true, // web server only: shared secret header, 404 when unset
	"POST /api/v1/affiliate/auth/login":            true,
	"POST /api/v1/affiliate/auth/register":         true,
	"POST /api/v1/affiliate/auth/logout":           true,
	"POST /api/v1/affiliate/auth/forgot-password":  true,
	"POST /api/v1/affiliate/auth/reset-password":   true,
	"POST /api/v1/affiliate/click":                 true,
	"POST /api/v1/backoffice/auth/login":           true,
	"POST /api/v1/backoffice/auth/logout":          true,
	"POST /api/v1/backoffice/auth/forgot-password": true,
	"POST /api/v1/backoffice/auth/reset-password":  true,
}

// Any signed-in member on purpose: own account, own tenant's shared data filtered inside the handler,
// or tools that re-enter the API with the caller's own checks.
var signedInRoutes = map[string]bool{
	"GET /api/v1/me":                          true,
	"GET /api/v1/notifications":               true, // counts scoped to the caller inside
	"GET /api/v1/seller-stores":               true, // filtered to the caller's stores
	"GET /api/v1/seller/members":              true, // non-admins only get their own record
	"GET /api/v1/subscription":                true,
	"GET /api/v1/billing/config":              true,
	"GET /api/v1/billing/plans":               true,
	"GET /api/v1/billing/tokens":              true,
	"GET /api/v1/support/tickets":             true,
	"GET /api/v1/support/tickets/{id}":        true,
	"POST /api/v1/support/tickets":            true,
	"POST /api/v1/support/tickets/{id}/reply": true,
	"POST /api/v1/support/feedback":           true,
	"GET /api/v1/support/chat":                true,
	"POST /api/v1/support/chat/messages":      true,
	"POST /api/v1/support/chat/read":          true,
	"POST /api/v1/spreadsheets/parse":         true, // file utility, no tenant data
	"POST /api/v1/spreadsheets/export-xlsx":   true,
	"POST /api/v1/ai/chat":                    true, // tools re-enter the API / ai_access.go
	"POST /api/v1/mcp":                        true, // same
}

// authzIdents mark a handler chain that authorizes beyond "signed in".
var authzIdents = map[string]bool{
	"protected": true, "protectedModule": true, "protectedAnyModule": true, "ownerOnly": true,
	"RequirePermission": true, "RequireAnyPermission": true, "RequireModule": true, "RequireAnyModule": true,
	"RequireOwnerOnly": true, "auth": true, "boAuth": true, "requireAffiliate": true, "affAuth": true,
}

type routeInfo struct {
	pattern string
	file    string
	idents  map[string]bool
}

func patternOf(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.BasicLit:
		s, _ := strconv.Unquote(v.Value)
		return s
	case *ast.BinaryExpr:
		return patternOf(v.X) + patternOf(v.Y)
	case *ast.Ident:
		switch v.Name {
		case "p":
			return "/api/v1/backoffice"
		}
		return "{" + v.Name + "}"
	}
	return "?"
}

func collectRoutes(t *testing.T) []routeInfo {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var out []routeInfo
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			// Wrapper parameters (func(http.HandlerFunc) http.Handler) are built from protected* in the router.
			params := map[string]bool{}
			for _, fld := range fn.Type.Params.List {
				if _, isFunc := fld.Type.(*ast.FuncType); isFunc {
					for _, n := range fld.Names {
						params[n.Name] = true
					}
				}
			}
			// Local helpers (withStatus := func(...) { return read(...) }) that wrap a guard count as one.
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				as, ok := n.(*ast.AssignStmt)
				if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
					return true
				}
				lit, ok := as.Rhs[0].(*ast.FuncLit)
				name, okName := as.Lhs[0].(*ast.Ident)
				if !ok || !okName {
					return true
				}
				ast.Inspect(lit.Body, func(m ast.Node) bool {
					if id, ok := m.(*ast.Ident); ok && (params[id.Name] || authzIdents[id.Name]) {
						params[name.Name] = true
					}
					return true
				})
				return true
			})
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || (sel.Sel.Name != "Handle" && sel.Sel.Name != "HandleFunc") || len(call.Args) != 2 {
					return true
				}
				if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "mux" {
					return true
				}
				ids := map[string]bool{}
				ast.Inspect(call.Args[1], func(m ast.Node) bool {
					switch v := m.(type) {
					case *ast.Ident:
						ids[v.Name] = true
						if params[v.Name] {
							ids["protected"] = true
						}
					case *ast.SelectorExpr:
						ids[v.Sel.Name] = true
					}
					return true
				})
				out = append(out, routeInfo{pattern: patternOf(call.Args[0]), file: f, idents: ids})
				return true
			})
		}
	}
	return out
}

func TestEveryRouteIsGuarded(t *testing.T) {
	var problems []string
	for _, r := range collectRoutes(t) {
		authz := false
		for id := range r.idents {
			if authzIdents[id] {
				authz = true
				break
			}
		}
		if authz {
			continue
		}
		signedIn := r.idents["requireAuth"] || r.idents["Authenticate"]
		switch {
		case signedIn && signedInRoutes[r.pattern]:
		case !signedIn && publicRoutes[r.pattern]:
		case signedIn:
			problems = append(problems, r.file+": "+r.pattern+" only requires sign-in; add a module/permission check (or list it in signedInRoutes after review)")
		default:
			problems = append(problems, r.file+": "+r.pattern+" has no authentication; guard it (or list it in publicRoutes after review)")
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}
