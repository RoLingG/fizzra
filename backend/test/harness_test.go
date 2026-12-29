package fizzratest

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/rolingg/fizzra/backend/internal/analyzer"
	"github.com/rolingg/fizzra/backend/internal/api"
	"github.com/rolingg/fizzra/backend/internal/config"
	"github.com/rolingg/fizzra/backend/internal/engine"
	"github.com/rolingg/fizzra/backend/internal/mcp"
	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/rule"
	"github.com/rolingg/fizzra/backend/internal/service"
	"github.com/rolingg/fizzra/backend/internal/store"
)

type testHarness struct {
	Cfg    *config.Config
	Data   store.Data
	Svc    *service.Service
	Engine *engine.Engine
	Router *gin.Engine
	MCP    *mcp.Server
}

func newHarness(t *testing.T) *testHarness {
	t.Helper()

	cfg := config.Default()
	cfg.Database.DSN = ":memory:"
	cfg.Workspace.Root = t.TempDir()
	cfg.Server.Mode = "test"

	log := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))

	db, err := store.Open(store.Options{DSN: ":memory:"}, log)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	data := store.NewData(db)
	if err := data.Migrate(); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	for _, r := range rule.BuiltinRulesAsModels() {
		copyRule := r
		if err := data.Rules().UpsertByName(&copyRule); err != nil {
			t.Fatalf("seed builtin rule %s: %v", r.Name, err)
		}
	}

	reg := analyzer.DefaultRegistry()
	avail := analyzer.NewAvailability(analyzer.NewExecRunner(log, cfg.Scan.PerToolTimeout))
	eng := engine.New(data, cfg, log, reg)
	if err := eng.ReloadRules(); err != nil {
		t.Fatalf("reload rules: %v", err)
	}
	svc := &service.Service{
		Data:     data,
		Cfg:      cfg,
		Log:      log,
		Registry: reg,
		Avail:    avail,
		Engine:   eng,
	}

	h := api.NewHandler(svc, log)
	router := api.NewRouter(h, api.RouterOptions{Config: cfg})
	mcpSrv := mcp.NewServer(mcp.ServerOptions{
		Svc:    svc,
		Data:   data,
		Engine: eng,
		Cfg:    cfg,
		Log:    log,
	})

	return &testHarness{
		Cfg:    cfg,
		Data:   data,
		Svc:    svc,
		Engine: eng,
		Router: router,
		MCP:    mcpSrv,
	}
}

func writeFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	return dir
}

func runSyncScan(t *testing.T, h *testHarness, projectID, dir string, analyzers []string, scope string) *model.Analysis {
	t.Helper()
	if scope == "" {
		scope = model.ScopeFull
	}
	a := &model.Analysis{
		ID:        model.NewID("ana"),
		ProjectID: projectID,
		Status:    model.StatusPending,
		Trigger:   model.TriggerManual,
		Scope:     scope,
		Path:      dir,
		Analyzers: model.StringSlice(analyzers),
	}
	if err := h.Data.Analyses().Create(a); err != nil {
		t.Fatalf("create analysis: %v", err)
	}
	if err := h.Engine.Run(t.Context(), a.ID); err != nil {
		t.Fatalf("engine run: %v", err)
	}
	got, err := h.Data.Analyses().Get(a.ID)
	if err != nil {
		t.Fatalf("reload analysis: %v", err)
	}
	return got
}
