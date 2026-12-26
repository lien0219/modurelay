package admin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (h *UserHandler) holdBatches() (service.AdminHoldBatches, bool) {
	provider, ok := h.adminService.(interface {
		HoldBatches() (service.AdminHoldBatches, bool)
	})
	if !ok {
		return nil, false
	}
	store, enabled := provider.HoldBatches()
	if !enabled || store == nil {
		return nil, false
	}
	return store, true
}

type holdBatchView struct {
	service.AdminHoldBatchReader
	actor    int64
	writable bool
}

func (h *UserHandler) batchReader(c *gin.Context) *holdBatchView {
	_, actor, ok := h.holdOperator(c)
	if !ok {
		return nil
	}
	provider, ok := h.adminService.(interface {
		HoldBatchReader() service.AdminHoldBatchReader
	})
	if ok {
		if reader := provider.HoldBatchReader(); reader != nil {
			_, writable := h.holdBatches()
			return &holdBatchView{AdminHoldBatchReader: reader, actor: actor, writable: writable}
		}
	}
	response.ErrorFrom(c, service.ErrBillingServiceUnavailable)
	return nil
}

func (h *UserHandler) batchWriter(c *gin.Context) (service.AdminHoldBatches, int64, bool) {
	_, actor, ok := h.holdOperator(c)
	if !ok {
		return nil, 0, false
	}
	store, ok := h.holdBatches()
	if !ok {
		response.Forbidden(c, "Submitting or applying a batch requires durable balance admission")
		return nil, 0, false
	}
	return store, actor, true
}

func (h *UserHandler) ScanHoldBatch(c *gin.Context) {
	view := h.batchReader(c)
	if view == nil {
		return
	}
	var cursor service.HoldCursor
	if c.Query("before") != "" || c.Query("after_user_id") != "" || c.Query("after_reservation_id") != "" {
		before, e1 := time.Parse(time.RFC3339Nano, c.Query("before"))
		uid, e2 := strconv.ParseInt(c.Query("after_user_id"), 10, 64)
		id, e3 := uuid.Parse(c.Query("after_reservation_id"))
		if e1 != nil || e2 != nil || e3 != nil || uid <= 0 || id == uuid.Nil || before.IsZero() || before.After(time.Now().Add(-2*time.Hour)) {
			response.BadRequest(c, "Invalid cursor")
			return
		}
		cursor = service.HoldCursor{Before: before, AfterUserID: uid, AfterReservationID: id}
	}
	if raw, set := c.GetQuery("user_id"); set {
		uid, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || uid <= 0 || (cursor.AfterUserID != 0 && cursor.AfterUserID != uid) {
			response.BadRequest(c, "Invalid wallet filter")
			return
		}
		cursor.WalletID = uid
	}
	if !h.holdReads.acquire(c) {
		return
	}
	defer h.holdReads.release()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	scan, err := view.ScanHoldBatch(ctx, view.actor, cursor)
	if err != nil {
		response.ErrorFrom(c, service.ErrBillingServiceUnavailable)
		return
	}
	// Preserve review classifications for the filter, not the snapshot
	// required to submit a selection.
	if !view.writable {
		for i := range scan.Items {
			scan.Items[i].Snapshot = ""
			scan.Items[i].WaiverSnapshot = ""
			scan.Items[i].ExceptionSnapshot = ""
		}
	}
	response.Success(c, scan)
}

func (h *UserHandler) ListLateHoldCharges(c *gin.Context) {
	view := h.batchReader(c)
	if view == nil {
		return
	}
	offset, ok := holdPageOffset(c)
	if !ok || !h.holdReads.acquire(c) {
		return
	}
	defer h.holdReads.release()
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	items, err := view.ListLateHoldCharges(ctx, offset)
	if err != nil {
		response.ErrorFrom(c, service.ErrBillingServiceUnavailable)
		return
	}
	response.Success(c, gin.H{"items": items[:min(len(items), 20)], "more": len(items) > 20})
}

func (h *UserHandler) ListHoldBatches(c *gin.Context) {
	view := h.batchReader(c)
	if view == nil {
		return
	}
	offset, ok := holdPageOffset(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	batches, err := view.ListHoldBatches(ctx, offset)
	if err != nil {
		response.ErrorFrom(c, service.ErrBillingServiceUnavailable)
		return
	}
	if !view.writable {
		for i := range batches {
			batches[i].CanApply = false
		}
	}
	response.Success(c, gin.H{"items": batches[:min(len(batches), 20)], "more": len(batches) > 20})
}

func holdBatchID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("batch_id"))
	if err != nil || id == uuid.Nil {
		response.BadRequest(c, "Invalid batch")
		return uuid.Nil, false
	}
	return id, true
}

func (h *UserHandler) GetHoldBatch(c *gin.Context) {
	view := h.batchReader(c)
	if view == nil {
		return
	}
	id, ok := holdBatchID(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
	defer cancel()
	batch, err := view.GetHoldBatch(ctx, view.actor, id)
	if err != nil {
		response.Error(c, http.StatusConflict, "Batch unavailable")
		return
	}
	batch.CanApply = view.writable && batch.CanApply
	response.Success(c, batch)
}

func decodeHoldBatch(c *gin.Context, body any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	decoder.DisallowUnknownFields()
	return decoder.Decode(body) == nil && decoder.Decode(new(any)) == io.EOF
}

func (h *UserHandler) PrepareHoldBatch(c *gin.Context) {
	store, actor, ok := h.batchWriter(c)
	if !ok {
		return
	}
	var req service.HoldBatchRequest
	if !decodeHoldBatch(c, &req) || !req.Verified || req.ID == uuid.Nil || len(req.Items) == 0 || len(req.Items) > 100 {
		response.BadRequest(c, "Invalid batch or missing verification")
		return
	}
	for _, v := range req.Items {
		if v.UserID <= 0 || len(v.Snapshot) != 64 || v.Reference == "" || v.ReservationID == "" {
			response.BadRequest(c, "Invalid selection")
			return
		}
	}
	if !h.verifyHoldOperator(c) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	batch, err := store.PrepareHoldBatch(ctx, actor, req)
	if err != nil {
		response.Error(c, http.StatusConflict, "Batch unconfirmed. Check history and rescan before retrying.")
		return
	}
	response.Success(c, batch)
}

func (h *UserHandler) ApplyHoldBatch(c *gin.Context) {
	store, actor, ok := h.batchWriter(c)
	if !ok {
		return
	}
	id, ok := holdBatchID(c)
	if !ok {
		return
	}
	var req service.HoldBatchConfirmation
	if !decodeHoldBatch(c, &req) || len(req.Digest) != 64 || !req.Verified || !req.ConfirmDrained {
		response.BadRequest(c, "Missing preview digest, verification or drain confirmation")
		return
	}
	if !h.verifyHoldOperator(c) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	batch, err := store.ApplyHoldBatch(ctx, actor, id, req)
	if err != nil {
		response.Error(c, http.StatusConflict, "Release unconfirmed. Check the saved batch and audit before retrying.")
		return
	}
	response.Success(c, batch)
}
