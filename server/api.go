package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

// apiHandler 提供 /api/... 接口与非 API 的静态前端托管。
type apiHandler struct {
	m     *Manager     // 业务管理器
	uiDir string       // 前端静态目录
	files http.Handler // 静态文件服务
}

// NewHandler 构造应用的 HTTP 处理器。
func NewHandler(m *Manager, uiDir string) http.Handler {
	if strings.TrimSpace(uiDir) == "" {
		uiDir = "ui"
	}
	return &apiHandler{m: m, uiDir: uiDir, files: http.FileServer(http.Dir(uiDir))}
}

// writeJSON 输出 JSON 响应。
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeAPIError 输出统一错误信封。
func writeAPIError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"success": false,
		"code":    code,
		"error":   message,
	})
}

// httpStatusForCode 将业务错误码映射为 HTTP 状态码。
func httpStatusForCode(code string) int {
	switch code {
	case CodeInstanceNotFound:
		return http.StatusNotFound
	case CodeInstanceExists, CodeDefaultNotDeletable, CodeInstanceBusy:
		return http.StatusConflict
	case CodeInvalidRequest, CodeInstanceIDInvalid, CodeInstanceNameEmpty,
		CodeConfigInvalid, CodeConfigHasAdvancedFields, CodeVerifyFailed, CodeFrpcBinaryMissing:
		return http.StatusBadRequest
	case CodeFrpcStartFailed, CodeInternalError:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

// writeManagerError 把 Manager 返回的错误转换为统一错误响应。
func writeManagerError(w http.ResponseWriter, err error) {
	code := ErrorCode(err)
	writeAPIError(w, httpStatusForCode(code), code, err.Error())
}

// decodeJSONBody 解析受限大小的 JSON 请求体；失败时写出错误响应并返回 false。
func decodeJSONBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		writeAPIError(w, http.StatusBadRequest, CodeInvalidRequest, "请求体不是合法 JSON: "+err.Error())
		return false
	}
	return true
}

// writeApplyResult 输出保存/应用结果。
func writeApplyResult(w http.ResponseWriter, res ApplyResult) {
	writeJSON(w, http.StatusOK, map[string]any{
		"success":   true,
		"message":   res.Message,
		"appliedBy": res.AppliedBy,
	})
}

// ServeHTTP 路由 API 请求，其余 GET/HEAD 请求走静态文件托管。
func (h *apiHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		h.handleAPI(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "仅支持 GET/HEAD")
		return
	}
	h.files.ServeHTTP(w, r)
}

// handleAPI 分发 /api/... 接口。
func (h *apiHandler) handleAPI(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/")
	parts := strings.Split(rest, "/")
	if len(parts) == 1 && parts[0] == "healthz" {
		if r.Method != http.MethodGet {
			writeAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "仅支持 GET")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true})
		return
	}
	if len(parts) == 0 || parts[0] != "instances" {
		writeAPIError(w, http.StatusNotFound, CodeInvalidRequest, "接口不存在")
		return
	}
	switch len(parts) {
	case 1: // /api/instances
		h.handleInstances(w, r)
		return
	case 2: // /api/instances/{id}
		if parts[1] == "" {
			writeAPIError(w, http.StatusBadRequest, CodeInstanceIDInvalid, "缺少实例 id")
			return
		}
		h.handleInstance(w, r, parts[1])
		return
	case 3: // /api/instances/{id}/{action}
		if parts[1] == "" {
			writeAPIError(w, http.StatusBadRequest, CodeInstanceIDInvalid, "缺少实例 id")
			return
		}
		h.handleInstanceAction(w, r, parts[1], parts[2])
		return
	default:
		writeAPIError(w, http.StatusNotFound, CodeInvalidRequest, "接口不存在")
	}
}

// handleInstances 处理 GET/POST /api/instances。
func (h *apiHandler) handleInstances(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		list, err := h.m.ListInstances()
		if err != nil {
			writeManagerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "instances": list})
	case http.MethodPost:
		var req struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if !decodeJSONBody(w, r, &req) {
			return
		}
		meta, err := h.m.CreateInstance(req.ID, req.Name)
		if err != nil {
			writeManagerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true, "instance": meta})
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "仅支持 GET/POST")
	}
}

// handleInstance 处理 PATCH/DELETE /api/instances/{id}。
func (h *apiHandler) handleInstance(w http.ResponseWriter, r *http.Request, id string) {
	switch r.Method {
	case http.MethodPatch:
		var req struct {
			Name    *string `json:"name"`
			Enabled *bool   `json:"enabled"`
		}
		if !decodeJSONBody(w, r, &req) {
			return
		}
		res, err := h.m.UpdateInstance(id, req.Name, req.Enabled)
		if err != nil {
			writeManagerError(w, err)
			return
		}
		writeApplyResult(w, res)
	case http.MethodDelete:
		if err := h.m.DeleteInstance(id); err != nil {
			writeManagerError(w, err)
			return
		}
		writeApplyResult(w, ApplyResult{AppliedBy: "deleted", Message: "实例已删除"})
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "仅支持 PATCH/DELETE")
	}
}

// handleInstanceAction 处理 /api/instances/{id}/{action} 下的各类操作。
func (h *apiHandler) handleInstanceAction(w http.ResponseWriter, r *http.Request, id, action string) {
	switch action {
	case "config":
		h.handleConfig(w, r, id)
	case "raw":
		h.handleRaw(w, r, id)
	case "log-config":
		h.handleLogConfig(w, r, id)
	case "status":
		h.handleStatus(w, r, id)
	case "restart":
		h.handleRestart(w, r, id)
	case "reload":
		h.handleReload(w, r, id)
	case "logs":
		h.handleLogs(w, r, id)
	default:
		writeAPIError(w, http.StatusNotFound, CodeInvalidRequest, "接口不存在")
	}
}

// saveConfigRequest 是 PUT config 的请求体（内嵌结构化配置字段）。
type saveConfigRequest struct {
	ApplyMode string `json:"applyMode"`
	FrpcConfig
}

// handleConfig 处理 GET/PUT /api/instances/{id}/config。
func (h *apiHandler) handleConfig(w http.ResponseWriter, r *http.Request, id string) {
	switch r.Method {
	case http.MethodGet:
		cfg, err := h.m.GetConfig(id)
		if err != nil {
			writeManagerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, cfg)
	case http.MethodPut:
		var req saveConfigRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		res, err := h.m.SaveStructuredConfig(id, req.FrpcConfig, req.ApplyMode)
		if err != nil {
			writeManagerError(w, err)
			return
		}
		writeApplyResult(w, res)
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "仅支持 GET/PUT")
	}
}

// handleRaw 处理 GET/PUT /api/instances/{id}/raw。
func (h *apiHandler) handleRaw(w http.ResponseWriter, r *http.Request, id string) {
	switch r.Method {
	case http.MethodGet:
		raw, err := h.m.GetRawConfig(id)
		if err != nil {
			writeManagerError(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(raw))
	case http.MethodPut:
		var req struct {
			Config    string `json:"config"`
			ApplyMode string `json:"applyMode"`
		}
		if !decodeJSONBody(w, r, &req) {
			return
		}
		res, err := h.m.SaveRawConfig(id, req.Config, req.ApplyMode)
		if err != nil {
			writeManagerError(w, err)
			return
		}
		writeApplyResult(w, res)
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "仅支持 GET/PUT")
	}
}

// handleLogConfig 处理 PUT /api/instances/{id}/log-config。
func (h *apiHandler) handleLogConfig(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPut {
		writeAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "仅支持 PUT")
		return
	}
	var req struct {
		LogLevel   string `json:"logLevel"`
		LogMaxDays int    `json:"logMaxDays"`
	}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	res, err := h.m.SaveLogConfig(id, req.LogLevel, req.LogMaxDays)
	if err != nil {
		writeManagerError(w, err)
		return
	}
	writeApplyResult(w, res)
}

// handleStatus 处理 GET /api/instances/{id}/status。
func (h *apiHandler) handleStatus(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		writeAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "仅支持 GET")
		return
	}
	st, err := h.m.Status(id)
	if err != nil {
		writeManagerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Success bool `json:"success"`
		Status
	}{Success: true, Status: st})
}

// handleRestart 处理 POST /api/instances/{id}/restart。
func (h *apiHandler) handleRestart(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "仅支持 POST")
		return
	}
	res, err := h.m.Restart(id)
	if err != nil {
		writeManagerError(w, err)
		return
	}
	writeApplyResult(w, res)
}

// handleReload 处理 POST /api/instances/{id}/reload。
func (h *apiHandler) handleReload(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		writeAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "仅支持 POST")
		return
	}
	res, err := h.m.Reload(id)
	if err != nil {
		writeManagerError(w, err)
		return
	}
	writeApplyResult(w, res)
}

// handleLogs 处理 GET/DELETE /api/instances/{id}/logs。
func (h *apiHandler) handleLogs(w http.ResponseWriter, r *http.Request, id string) {
	switch r.Method {
	case http.MethodGet:
		logs, err := h.m.Logs(id)
		if err != nil {
			writeManagerError(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte(logs))
	case http.MethodDelete:
		if err := h.m.ClearLogs(id); err != nil {
			writeManagerError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"success": true})
	default:
		writeAPIError(w, http.StatusMethodNotAllowed, CodeInvalidRequest, "仅支持 GET/DELETE")
	}
}
