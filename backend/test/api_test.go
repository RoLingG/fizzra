package fizzratest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rolingg/fizzra/backend/internal/model"
	"github.com/rolingg/fizzra/backend/internal/service"
)

func doJSON(t *testing.T, h *testHarness, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.Router.ServeHTTP(rec, req)
	return rec
}

func TestAPICoreContractsTriageDiffAndProviderMasking(t *testing.T) {
	ctx := t.Context()
	h := newHarness(t)

	if rec := doJSON(t, h, http.MethodGet, "/healthz", nil); rec.Code != http.StatusOK {
		t.Fatalf("healthz status=%d", rec.Code)
	}

	dir := writeFixture(t, map[string]string{
		"go.mod":  "module apidemo\n\ngo 1.24\n",
		"main.go": "package apidemo\n\nfunc Run() { panic(\"x\") }\n",
	})

	proj, err := h.Svc.CreateProject(ctx, service.CreateProjectInput{
		Name: "api-demo", LocalPath: dir, Language: model.LanguageGo, Analyzers: []string{"custom"},
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	a1 := runSyncScan(t, h, proj.ID, dir, []string{"custom"}, model.ScopeFull)
	a2 := runSyncScan(t, h, proj.ID, dir, []string{"custom"}, model.ScopeFull)

	// 1. Diff 接口
	diffRec := doJSON(t, h, http.MethodGet, "/api/v1/analyses/"+a2.ID+"/diff?base="+a1.ID, nil)
	if diffRec.Code != http.StatusOK {
		t.Fatalf("diff status=%d body=%s", diffRec.Code, diffRec.Body.String())
	}

	// 状态接口支持备注并返回持久化后的字段
	listRec := doJSON(t, h, http.MethodGet, "/api/v1/analyses/"+a2.ID+"/issues", nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list issues status=%d", listRec.Code)
	}
	var listEnv struct {
		Data []model.Issue `json:"data"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listEnv); err != nil || len(listEnv.Data) == 0 {
		t.Fatalf("decode issues: err=%v len=%d", err, len(listEnv.Data))
	}
	patchRec := doJSON(t, h, http.MethodPatch, "/api/v1/issues/"+listEnv.Data[0].ID, map[string]string{
		"status": model.IssueStatusIgnored,
		"note":   "reviewed via API",
	})
	if patchRec.Code != http.StatusOK || !strings.Contains(patchRec.Body.String(), "reviewed via API") {
		t.Fatalf("patch triage failed: code=%d body=%s", patchRec.Code, patchRec.Body.String())
	}

	// 3. 零 Token Prompt Pack 接口
	packRec := doJSON(t, h, http.MethodGet, "/api/v1/analyses/"+a1.ID+"/ai/prompt-pack?lang=zh", nil)
	if packRec.Code != http.StatusOK || !strings.Contains(packRec.Body.String(), "fizzra_verify") {
		t.Fatalf("prompt-pack failed: code=%d", packRec.Code)
	}

	// 4. AI 模型配置密钥绝不以明文回传
	secretKey := "sk-super-secret-value-9876543210"
	createRec := doJSON(t, h, http.MethodPost, "/api/v1/ai/providers", map[string]any{
		"name":     "local-ollama",
		"protocol": "openai",
		"baseUrl":  "http://127.0.0.1:11434/v1",
		"apiKey":   secretKey,
		"model":    "qwen2.5-coder:14b",
	})
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create provider code=%d body=%s", createRec.Code, createRec.Body.String())
	}
	if strings.Contains(createRec.Body.String(), secretKey) {
		t.Fatalf("plain API key leaked in create response")
	}
	getProvRec := doJSON(t, h, http.MethodGet, "/api/v1/ai/providers", nil)
	if getProvRec.Code != http.StatusOK || strings.Contains(getProvRec.Body.String(), secretKey) {
		t.Fatalf("plain API key leaked or list failed: code=%d", getProvRec.Code)
	}

	// 运行时扫描并发设置，校验合法保存、越界拒绝与传 0 恢复默认
	setConcRec := doJSON(t, h, http.MethodPut, "/api/v1/system/concurrency", map[string]any{
		"concurrency":      2,
		"heavyConcurrency": 1,
	})
	if setConcRec.Code != http.StatusOK || !strings.Contains(setConcRec.Body.String(), `"scanConcurrency":2`) {
		t.Fatalf("set concurrency failed: code=%d body=%s", setConcRec.Code, setConcRec.Body.String())
	}
	badConcRec := doJSON(t, h, http.MethodPut, "/api/v1/system/concurrency", map[string]any{
		"concurrency": 99,
	})
	if badConcRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for out-of-range concurrency, got %d", badConcRec.Code)
	}
	resetConcRec := doJSON(t, h, http.MethodPut, "/api/v1/system/concurrency", map[string]any{
		"concurrency":      0,
		"heavyConcurrency": 0,
	})
	if resetConcRec.Code != http.StatusOK {
		t.Fatalf("reset concurrency failed: code=%d body=%s", resetConcRec.Code, resetConcRec.Body.String())
	}
}
