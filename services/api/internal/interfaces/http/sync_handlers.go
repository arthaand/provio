package httpapi

import (
	"net/http"
	"strconv"
	"time"

	syncapp "sentrix/api/internal/application/synchronization"
	"sentrix/api/internal/ports/repositories"
)

type syncHandlers struct {
	svc *syncapp.Service
}

type syncRequestDTO struct {
	SKU       string `json:"sku"`
	Warehouse string `json:"warehouse"`
}

// create queues a stock push for one SKU. 202 means a new job was queued;
// 200 means an identical job already existed.
func (h *syncHandlers) create(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	var req syncRequestDTO
	if !decodeJSON(w, r, &req) {
		return
	}
	res, err := h.svc.RequestStockPush(r.Context(), p.MerchantID, req.SKU, req.Warehouse, syncapp.TriggerManual)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	status := http.StatusOK
	if res.Created {
		status = http.StatusAccepted
	}
	writeJSON(w, status, map[string]any{
		"job_id":               res.JobID,
		"created":              res.Created,
		"requested_qty":        res.RequestedQty,
		"integration_store_id": res.StoreID,
	})
}

func (h *syncHandlers) list(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	jobs, err := h.svc.ListJobs(r.Context(), p.MerchantID, repositories.JobFilter{
		Status: q.Get("status"), SKU: q.Get("sku"), Limit: limit,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(jobs))
	for _, j := range jobs {
		items = append(items, jobJSON(j))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *syncHandlers) get(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("jobId")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusBadRequest, "validation_error", "jobId must be a UUID")
		return
	}
	job, attempts, err := h.svc.GetJob(r.Context(), p.MerchantID, id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	out := jobJSON(job)
	list := make([]map[string]any, 0, len(attempts))
	for _, a := range attempts {
		list = append(list, map[string]any{
			"attempt_no":    a.AttemptNo,
			"outcome":       a.Outcome,
			"error_code":    a.ErrorCode,
			"error_summary": a.ErrorSummary,
			"started_at":    a.StartedAt,
			"finished_at":   a.FinishedAt,
		})
	}
	out["attempts"] = list
	writeJSON(w, http.StatusOK, out)
}

func (h *syncHandlers) retry(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("jobId")
	if !uuidPattern.MatchString(id) {
		writeError(w, http.StatusBadRequest, "validation_error", "jobId must be a UUID")
		return
	}
	if err := h.svc.Retry(r.Context(), p.MerchantID, id); err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"job_id": id, "status": "PENDING"})
}

// logs returns sync logs newest first. Pass next_before from the previous page
// as ?before= to read older entries.
func (h *syncHandlers) logs(w http.ResponseWriter, r *http.Request) {
	p, ok := requirePrincipal(w, r)
	if !ok {
		return
	}
	limit, ok := limitParam(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	f := repositories.LogFilter{SKU: q.Get("sku"), Result: q.Get("result"), Limit: limit}
	if v := q.Get("before"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "validation_error", "before must be an RFC 3339 timestamp")
			return
		}
		f.Before = &t
	}
	logs, err := h.svc.ListLogs(r.Context(), p.MerchantID, f)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	items := make([]map[string]any, 0, len(logs))
	for _, l := range logs {
		items = append(items, map[string]any{
			"id":                   l.ID,
			"operation_id":         l.OperationID,
			"correlation_id":       l.CorrelationID,
			"provider":             l.ProviderCode,
			"integration_store_id": l.StoreID,
			"sku":                  l.SKU,
			"external_sku":         l.ExternalSKU,
			"operation_type":       l.OperationType,
			"direction":            l.Direction,
			"previous_qty":         l.PreviousQty,
			"requested_qty":        l.RequestedQty,
			"result":               l.Result,
			"error_code":           l.ErrorCode,
			"retry_status":         l.RetryStatus,
			"occurred_at":          l.OccurredAt,
		})
	}
	resp := map[string]any{"items": items}
	if len(logs) > 0 && len(logs) == f.Limit {
		resp["next_before"] = logs[len(logs)-1].OccurredAt.Format(time.RFC3339Nano)
	}
	writeJSON(w, http.StatusOK, resp)
}

func jobJSON(j repositories.SyncJobView) map[string]any {
	return map[string]any{
		"job_id":               j.ID,
		"status":               j.Status,
		"provider":             j.ProviderCode,
		"job_type":             j.JobType,
		"direction":            j.Direction,
		"trigger":              j.Trigger,
		"correlation_id":       j.CorrelationID,
		"attempt_count":        j.AttemptCount,
		"max_attempts":         j.MaxAttempts,
		"next_attempt_at":      j.NextAttemptAt,
		"created_at":           j.CreatedAt,
		"updated_at":           j.UpdatedAt,
		"finished_at":          j.FinishedAt,
		"sku":                  j.SKU,
		"warehouse":            j.Warehouse,
		"integration_store_id": j.StoreID,
		"previous_qty":         j.PreviousQty,
		"requested_qty":        j.RequestedQty,
		"applied_qty":          j.AppliedQty,
		"item_status":          j.ItemStatus,
		"error_code":           j.ErrorCode,
	}
}

func limitParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return 0, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		writeError(w, http.StatusBadRequest, "validation_error", "limit must be a positive integer")
		return 0, false
	}
	return n, true
}
