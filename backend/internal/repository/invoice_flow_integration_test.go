//go:build integration

package repository

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

var invoiceFlowRedeemCodeSeq atomic.Uint64

func invoiceFlowService(t *testing.T) *service.InvoiceService {
	t.Helper()
	settings := NewSettingRepository(testEntClient(t))
	previous, err := settings.GetValue(context.Background(), service.SettingKeyInvoiceEnabled)
	require.NoError(t, err)
	require.NoError(t, settings.Set(context.Background(), service.SettingKeyInvoiceEnabled, "true"))
	t.Cleanup(func() {
		require.NoError(t, settings.Set(context.Background(), service.SettingKeyInvoiceEnabled, previous))
	})
	return service.NewInvoiceService(NewInvoiceRepository(integrationDB), settings)
}

func invoiceFlowUser(t *testing.T) int64 {
	t.Helper()
	var id int64
	require.NoError(t, integrationDB.QueryRow(`INSERT INTO users (email,password_hash,balance,total_recharged)
		VALUES ($1,'integration-test-only',999999,999999) RETURNING id`,
		fmt.Sprintf("invoice-%d@example.test", time.Now().UnixNano())).Scan(&id))
	t.Cleanup(func() {
		_, err := integrationDB.Exec(`DELETE FROM invoice_applications WHERE user_id=$1`, id)
		require.NoError(t, err)
		_, err = integrationDB.Exec(`DELETE FROM payment_orders WHERE user_id=$1`, id)
		require.NoError(t, err)
		_, err = integrationDB.Exec(`DELETE FROM redeem_codes WHERE used_by=$1`, id)
		require.NoError(t, err)
		_, err = integrationDB.Exec(`DELETE FROM users WHERE id=$1`, id)
		require.NoError(t, err)
	})
	return id
}

func invoiceFlowPayment(t *testing.T, userID int64, paid, wallet, refund, currency, status, orderType string) int64 {
	t.Helper()
	var id int64
	require.NoError(t, integrationDB.QueryRow(`INSERT INTO payment_orders
		(user_id,amount,pay_amount,refund_amount,provider_snapshot,status,order_type,expires_at,paid_at,completed_at)
		VALUES ($1,$2,$3,$4,jsonb_build_object('currency',$5::text),$6,$7,NOW(),NOW(),NOW()) RETURNING id`,
		userID, wallet, paid, refund, currency, status, orderType).Scan(&id))
	return id
}

func invoiceFlowRedeem(t *testing.T, userID int64, value, codeType, status string) string {
	t.Helper()
	code := fmt.Sprintf("inv-%d-%d", time.Now().UnixNano(), invoiceFlowRedeemCodeSeq.Add(1))
	_, err := integrationDB.Exec(`INSERT INTO redeem_codes (code,type,value,status,used_by,used_at)
		VALUES ($1,$2,$3,$4::text,$5,CASE WHEN $4::text='used' THEN NOW()-INTERVAL '5 years' END)`, code, codeType, value, status, userID)
	require.NoError(t, err)
	return code
}

func invoiceFlowInput(amount int64) service.InvoiceInput {
	return service.InvoiceInput{AmountCents: amount, InvoiceType: "vat_normal", TitleType: "enterprise",
		Title: "发票集成测试企业", TaxNumber: "913100001234567890", Email: "finance@example.test"}
}

func TestInvoiceFlowThresholdOwnershipAndDisabledHistory(t *testing.T) {
	svc := invoiceFlowService(t)
	ctx := context.Background()
	userID := invoiceFlowUser(t)
	otherID := invoiceFlowUser(t)

	// A large current balance or cached total is not a recharge ledger.
	_, err := svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.ErrorIs(t, err, service.ErrInvoiceFunds)
	invoiceFlowPayment(t, userID, "299.99", "299.99", "0", "CNY", "COMPLETED", "balance")
	_, err = svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.ErrorIs(t, err, service.ErrInvoiceFunds)
	invoiceFlowPayment(t, userID, "0.01", "0.01", "0", "CNY", "COMPLETED", "balance")
	_, err = svc.Create(ctx, userID, invoiceFlowInput(29999))
	require.ErrorIs(t, err, service.ErrInvoiceAmount)
	inv, err := svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.NoError(t, err)
	require.Equal(t, "pending", inv.Status)
	require.NotEmpty(t, inv.ApplicationNo)

	_, err = svc.Get(ctx, inv.ID, otherID)
	require.ErrorIs(t, err, service.ErrInvoiceNotFound)
	_, err = svc.Cancel(ctx, inv.ID, otherID)
	require.ErrorIs(t, err, service.ErrInvoiceNotFound)
	items, total, err := svc.List(ctx, service.InvoiceFilter{UserID: otherID, Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, items)

	require.NoError(t, svc.SetEnabled(ctx, false))
	_, err = svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.ErrorIs(t, err, service.ErrInvoiceDisabled)
	historical, err := svc.Get(ctx, inv.ID, userID)
	require.NoError(t, err)
	require.Equal(t, inv.ID, historical.ID)
	cancelled, err := svc.Cancel(ctx, inv.ID, userID)
	require.NoError(t, err)
	require.Equal(t, "cancelled", cancelled.Status)
	quota, err := svc.Eligibility(ctx, userID)
	require.NoError(t, err)
	require.False(t, quota.Enabled)
	require.Equal(t, int64(30000), quota.AvailableAmountCents)
}

func TestInvoiceFlowConcurrentReservationsCannotExceedRechargeAmount(t *testing.T) {
	svc := invoiceFlowService(t)
	userID := invoiceFlowUser(t)
	invoiceFlowPayment(t, userID, "600", "600", "0", "CNY", "COMPLETED", "balance")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	start := make(chan struct{})
	results := make(chan error, 12)
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := svc.Create(ctx, userID, invoiceFlowInput(30000))
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		} else {
			require.ErrorIs(t, err, service.ErrInvoiceFunds)
		}
	}
	require.Equal(t, 2, success)
	quota, err := svc.Eligibility(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, int64(60000), quota.ReservedAmountCents)
	require.Zero(t, quota.AvailableAmountCents)
}

func TestInvoiceFlowCountsNetWalletRechargeAcrossCurrencies(t *testing.T) {
	svc := invoiceFlowService(t)
	ctx := context.Background()
	userID := invoiceFlowUser(t)
	// Amount is credited wallet value, including any bonus; refunds use the same units.
	invoiceFlowPayment(t, userID, "600", "120", "20", "CNY", "PARTIALLY_REFUNDED", "balance")
	invoiceFlowPayment(t, userID, "10", "100", "0", "USD", "COMPLETED", "balance")
	invoiceFlowPayment(t, userID, "1000", "1000", "0", "CNY", "COMPLETED", "subscription")
	invoiceFlowPayment(t, userID, "1000", "1000", "0", "CNY", "PENDING", "balance")
	invoiceFlowPayment(t, userID, "1000", "1000", "1000", "CNY", "REFUNDED", "balance")
	unknownID := invoiceFlowPayment(t, userID, "0", "100", "0", "", "COMPLETED", "balance")
	_, err := integrationDB.Exec(`UPDATE payment_orders SET provider_snapshot=NULL,paid_at=NULL,completed_at=NOW()-INTERVAL '5 years' WHERE id=$1`, unknownID)
	require.NoError(t, err)
	quota, err := svc.Eligibility(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, int64(30000), quota.TotalRechargedCents)
	require.Equal(t, int64(30000), quota.AvailableAmountCents)
	_, err = svc.Create(ctx, userID, invoiceFlowInput(30001))
	require.ErrorIs(t, err, service.ErrInvoiceFunds)
	_, err = svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.NoError(t, err)
}

func TestInvoiceFlowReviewReleasesRejectedAndPreservesIssuedQuota(t *testing.T) {
	svc := invoiceFlowService(t)
	ctx := context.Background()
	userID := invoiceFlowUser(t)
	invoiceFlowPayment(t, userID, "300", "300", "0", "CNY", "COMPLETED", "balance")
	inv, err := svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.NoError(t, err)
	_, err = svc.Update(ctx, inv.ID, service.InvoiceUpdate{Status: "processing"})
	require.NoError(t, err)
	_, err = svc.Cancel(ctx, inv.ID, userID)
	require.ErrorIs(t, err, service.ErrInvoiceStatus)
	_, err = svc.Update(ctx, inv.ID, service.InvoiceUpdate{Status: "rejected", AdminRemark: "请核实税号"})
	require.NoError(t, err)
	inv, err = svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.NoError(t, err)
	_, err = svc.Update(ctx, inv.ID, service.InvoiceUpdate{Status: "issued", InvoiceNumber: "00012345678901234567"})
	require.ErrorIs(t, err, service.ErrInvoiceDocumentRequired)
	invoiceFlowDocument(t, svc, inv.ID)
	issued, err := svc.Update(ctx, inv.ID, service.InvoiceUpdate{Status: "issued", InvoiceNumber: "00012345678901234567"})
	require.NoError(t, err)
	require.NotNil(t, issued.ProcessedAt)
	_, err = svc.Update(ctx, inv.ID, service.InvoiceUpdate{Status: "rejected", AdminRemark: "late rejection"})
	require.ErrorIs(t, err, service.ErrInvoiceStatus)
	_, err = svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.ErrorIs(t, err, service.ErrInvoiceFunds)
	_, err = integrationDB.Exec(`UPDATE invoice_applications SET amount_cents=29999 WHERE id=$1`, inv.ID)
	require.Error(t, err, "database must independently reject an amount below the 300-unit minimum")
}

func TestInvoiceFlowDomesticProviderWithoutCurrencySnapshot(t *testing.T) {
	svc := invoiceFlowService(t)
	userID := invoiceFlowUser(t)
	for _, provider := range []string{"alipay", "wxpay", "easypay"} {
		id := invoiceFlowPayment(t, userID, "100", "100", "0", "", "COMPLETED", "balance")
		_, err := integrationDB.Exec(`UPDATE payment_orders SET provider_snapshot=jsonb_build_object('provider_key',$2::text) WHERE id=$1`, id, provider)
		require.NoError(t, err)
	}
	quota, err := svc.Eligibility(context.Background(), userID)
	require.NoError(t, err)
	require.Equal(t, int64(30000), quota.AvailableAmountCents)
}

func TestInvoiceFlowFailedRefundRestoresEligibilityAndUnknownPendingStaysHeld(t *testing.T) {
	svc := invoiceFlowService(t)
	userID := invoiceFlowUser(t)
	invoiceFlowPayment(t, userID, "300", "300", "300", "CNY", "REFUND_FAILED", "balance")
	// Legacy pending refunds without a stored amount must remain fully reserved.
	invoiceFlowPayment(t, userID, "600", "600", "0", "CNY", "REFUND_PENDING", "balance")
	quota, err := svc.Eligibility(context.Background(), userID)
	require.NoError(t, err)
	require.Equal(t, int64(30000), quota.AvailableAmountCents)
	_, err = svc.Create(context.Background(), userID, invoiceFlowInput(30000))
	require.NoError(t, err)
}

func TestInvoiceFlowPartialRefundOnlyReservesItsWalletAmount(t *testing.T) {
	svc := invoiceFlowService(t)
	ctx := context.Background()
	userID := invoiceFlowUser(t)
	orderID := invoiceFlowPayment(t, userID, "600", "600", "0", "CNY", "COMPLETED", "balance")
	_, err := svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.NoError(t, err)
	repo := NewInvoiceRepository(integrationDB)
	tx, err := testEntClient(t).Tx(ctx)
	require.NoError(t, err)
	defer tx.Rollback()
	order, err := tx.PaymentOrder.Get(ctx, orderID)
	require.NoError(t, err)
	// A 400-unit refund leaves only 200 units behind an existing 300-unit invoice.
	require.ErrorIs(t, repo.BeforeRefund(ctx, tx.Client(), order, 400), service.ErrInvoiceRefund)
	// A 100-unit refund is still possible; reservations do not block every refund.
	require.NoError(t, repo.BeforeRefund(ctx, tx.Client(), order, 100))
	_, err = tx.PaymentOrder.UpdateOneID(orderID).SetRefundAmount(100).SetStatus("REFUNDING").Save(ctx)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	quota, err := svc.Eligibility(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, int64(50000), quota.TotalRechargedCents)
	require.Equal(t, int64(20000), quota.AvailableAmountCents)
	_, err = svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.ErrorIs(t, err, service.ErrInvoiceFunds)
}

func TestInvoiceFlowConcurrentRefundAndApplicationCannotSpendSameQuota(t *testing.T) {
	svc := invoiceFlowService(t)
	userID := invoiceFlowUser(t)
	orderID := invoiceFlowPayment(t, userID, "300", "300", "0", "CNY", "COMPLETED", "balance")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	start := make(chan struct{})
	applicationResult := make(chan error, 1)
	refundResult := make(chan error, 1)
	go func() {
		<-start
		_, err := svc.Create(ctx, userID, invoiceFlowInput(30000))
		applicationResult <- err
	}()
	go func() {
		<-start
		tx, err := testEntClient(t).Tx(ctx)
		if err != nil {
			refundResult <- err
			return
		}
		defer tx.Rollback()
		order, err := tx.PaymentOrder.Get(ctx, orderID)
		if err == nil {
			err = NewInvoiceRepository(integrationDB).BeforeRefund(ctx, tx.Client(), order, 300)
		}
		if err == nil {
			_, err = tx.PaymentOrder.UpdateOneID(orderID).SetStatus("REFUNDING").SetRefundAmount(300).Save(ctx)
		}
		if err == nil {
			err = tx.Commit()
		}
		refundResult <- err
	}()
	close(start)
	applicationErr, refundErr := <-applicationResult, <-refundResult
	if applicationErr == nil {
		require.ErrorIs(t, refundErr, service.ErrInvoiceRefund)
	} else {
		require.ErrorIs(t, applicationErr, service.ErrInvoiceFunds)
		require.NoError(t, refundErr)
	}
}

func invoiceFlowDocument(t *testing.T, svc *service.InvoiceService, id int64) *service.Invoice {
	t.Helper()
	inv, err := svc.UploadDocument(context.Background(), id, "electronic-invoice.pdf", "application/pdf", []byte("%PDF-1.4\n1 0 obj<</Type /Catalog>>endobj\n%%EOF\n"))
	require.NoError(t, err)
	require.NotNil(t, inv.Document)
	return inv
}

func TestInvoiceFlowPreviouslyIssuedQuotaCannotBeInvoicedAgain(t *testing.T) {
	svc := invoiceFlowService(t)
	ctx := context.Background()
	userID := invoiceFlowUser(t)
	invoiceFlowPayment(t, userID, "300", "300", "0", "CNY", "COMPLETED", "balance")
	input := invoiceFlowInput(30000)
	input.Contact = "测试联系人13800000000"
	input.RequestedIssueDate = "2026-10-23"
	inv, err := svc.Create(ctx, userID, input)
	require.NoError(t, err)
	require.Equal(t, input.Contact, inv.Contact)
	require.Equal(t, input.RequestedIssueDate, inv.RequestedIssueDate)
	invoiceFlowDocument(t, svc, inv.ID)
	_, err = svc.Update(ctx, inv.ID, service.InvoiceUpdate{Status: "issued", InvoiceNumber: "00001"})
	require.NoError(t, err)
	invoiceFlowPayment(t, userID, "200", "200", "0", "CNY", "COMPLETED", "balance")
	quota, err := svc.Eligibility(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, int64(50000), quota.TotalRechargedCents)
	require.Equal(t, int64(30000), quota.ReservedAmountCents)
	require.Equal(t, int64(20000), quota.AvailableAmountCents)
	_, err = svc.Create(ctx, userID, invoiceFlowInput(50000))
	require.ErrorIs(t, err, service.ErrInvoiceFunds)
	_, err = svc.Create(ctx, userID, invoiceFlowInput(20000))
	require.ErrorIs(t, err, service.ErrInvoiceAmount)
	invoiceFlowPayment(t, userID, "100", "100", "0", "CNY", "COMPLETED", "balance")
	next, err := svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.NoError(t, err)
	require.Equal(t, int64(30000), next.AmountCents)
}

func TestInvoiceFlowDocumentOwnershipVisibilityAndIssuedImmutability(t *testing.T) {
	svc := invoiceFlowService(t)
	ctx := context.Background()
	userID := invoiceFlowUser(t)
	otherID := invoiceFlowUser(t)
	invoiceFlowPayment(t, userID, "600", "600", "0", "CNY", "COMPLETED", "balance")
	inv, err := svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.NoError(t, err)
	inv = invoiceFlowDocument(t, svc, inv.ID)
	document, err := svc.GetDocument(ctx, inv.ID, 0)
	require.NoError(t, err)
	require.Equal(t, inv.Document.SHA256, document.SHA256)
	_, err = svc.GetDocument(ctx, inv.ID, userID)
	require.ErrorIs(t, err, service.ErrInvoiceDocumentNotFound)
	// A draft PDF may be corrected while the application is awaiting finance.
	invoiceFlowDocument(t, svc, inv.ID)
	_, err = svc.Update(ctx, inv.ID, service.InvoiceUpdate{Status: "issued", InvoiceNumber: "issued-0001"})
	require.NoError(t, err)
	document, err = svc.GetDocument(ctx, inv.ID, userID)
	require.NoError(t, err)
	require.NotEmpty(t, document.Content)
	_, err = svc.GetDocument(ctx, inv.ID, otherID)
	require.ErrorIs(t, err, service.ErrInvoiceDocumentNotFound)
	_, err = svc.UploadDocument(ctx, inv.ID, "replacement.pdf", "application/pdf", document.Content)
	require.ErrorIs(t, err, service.ErrInvoiceStatus)
	// Lists expose safe metadata and never include the PDF bytes.
	items, total, err := svc.List(ctx, service.InvoiceFilter{UserID: userID, Page: 1, PageSize: 20})
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.NotNil(t, items[0].Document)
	exported, err := svc.Export(ctx, service.InvoiceFilter{IDs: []int64{inv.ID}})
	require.NoError(t, err)
	require.Len(t, exported, 1)
	require.Equal(t, inv.ID, exported[0].ID)
}

func TestInvoiceFlowLegacyIssuedPDFCanBeBackfilledWithoutReopening(t *testing.T) {
	svc := invoiceFlowService(t)
	ctx := context.Background()
	userID := invoiceFlowUser(t)
	invoiceFlowPayment(t, userID, "300", "300", "0", "CNY", "COMPLETED", "balance")
	inv, err := svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.NoError(t, err)
	// Simulate an invoice issued before the PDF feature was introduced.
	_, err = integrationDB.Exec(`UPDATE invoice_applications SET status='issued',invoice_number='legacy-001' WHERE id=$1`, inv.ID)
	require.NoError(t, err)
	existing, err := svc.Get(ctx, inv.ID, userID)
	require.NoError(t, err)
	require.Nil(t, existing.Document)
	backfilled := invoiceFlowDocument(t, svc, inv.ID)
	require.Equal(t, "issued", backfilled.Status)
	require.Equal(t, "legacy-001", backfilled.InvoiceNumber)
	_, err = svc.GetDocument(ctx, inv.ID, userID)
	require.NoError(t, err)
}

func TestInvoiceFlowConcurrentPDFReplacementAndIssueAreConsistent(t *testing.T) {
	svc := invoiceFlowService(t)
	ctx := context.Background()
	userID := invoiceFlowUser(t)
	invoiceFlowPayment(t, userID, "1200", "1200", "0", "CNY", "COMPLETED", "balance")
	for index := 0; index < 4; index++ {
		inv, err := svc.Create(ctx, userID, invoiceFlowInput(30000))
		require.NoError(t, err)
		invoiceFlowDocument(t, svc, inv.ID)
		replacement := []byte(fmt.Sprintf("%%PDF-1.4\nreplacement %d\n%%%%EOF\n", index))
		start := make(chan struct{})
		var uploaded *service.Invoice
		var uploadErr, issueErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			uploaded, uploadErr = svc.UploadDocument(ctx, inv.ID, "corrected.pdf", "application/pdf", replacement)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, issueErr = svc.Update(ctx, inv.ID, service.InvoiceUpdate{Status: "issued", InvoiceNumber: fmt.Sprintf("issue-%d", index)})
		}()
		close(start)
		wg.Wait()
		require.NoError(t, issueErr)
		final, err := svc.Get(ctx, inv.ID, userID)
		require.NoError(t, err)
		require.Equal(t, "issued", final.Status)
		require.NotNil(t, final.Document)
		if uploadErr == nil {
			require.Equal(t, uploaded.Document.SHA256, final.Document.SHA256)
		} else {
			require.ErrorIs(t, uploadErr, service.ErrInvoiceStatus)
		}
		_, err = svc.UploadDocument(ctx, inv.ID, "too-late.pdf", "application/pdf", replacement)
		require.ErrorIs(t, err, service.ErrInvoiceStatus)
	}
}

func TestInvoiceFlowHistoricalAndFreeBalanceRedemptionsCount(t *testing.T) {
	svc := invoiceFlowService(t)
	ctx := context.Background()
	userID := invoiceFlowUser(t)
	invoiceFlowRedeem(t, userID, "800", "balance", "used")
	quota, err := svc.Eligibility(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, int64(80000), quota.TotalRechargedCents)
	require.Equal(t, int64(80000), quota.AvailableAmountCents)
	inv, err := svc.Create(ctx, userID, invoiceFlowInput(80000))
	require.NoError(t, err)
	require.Equal(t, int64(80000), inv.AmountCents, "platform $800 maps to CNY 800 without conversion")
	quota, err = svc.Eligibility(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, int64(80000), quota.ReservedAmountCents)
	require.Zero(t, quota.AvailableAmountCents)
}

func TestInvoiceFlowRedemptionsExcludeOtherUsersUnusedAndNonBalanceCodes(t *testing.T) {
	svc := invoiceFlowService(t)
	userID := invoiceFlowUser(t)
	otherID := invoiceFlowUser(t)
	invoiceFlowRedeem(t, otherID, "800", "balance", "used")
	invoiceFlowRedeem(t, userID, "800", "balance", "unused")
	for _, codeType := range []string{"concurrency", "subscription", "admin_balance", "activity_reward", "affiliate_balance"} {
		invoiceFlowRedeem(t, userID, "800", codeType, "used")
	}
	quota, err := svc.Eligibility(context.Background(), userID)
	require.NoError(t, err)
	require.Zero(t, quota.TotalRechargedCents)
}

func TestInvoiceFlowPaymentLinkedRedemptionsNeverCountTwice(t *testing.T) {
	svc := invoiceFlowService(t)
	for _, tc := range []struct {
		status string
		refund string
		want   int64
	}{
		{"COMPLETED", "0", 10000},
		{"REFUND_FAILED", "100", 10000},
		{"PARTIALLY_REFUNDED", "25", 7500},
		{"REFUND_REQUESTED", "25", 7500},
		{"REFUNDING", "25", 7500},
		{"REFUND_PENDING", "25", 7500},
		{"REFUND_PENDING", "0", 0},
		{"REFUNDED", "100", 0},
		{"FAILED", "0", 0},
		{"PENDING", "0", 0},
	} {
		t.Run(tc.status+"/"+tc.refund, func(t *testing.T) {
			userID := invoiceFlowUser(t)
			code := invoiceFlowRedeem(t, userID, "100", "balance", "used")
			orderID := invoiceFlowPayment(t, userID, "80", "100", tc.refund, "USD", tc.status, "balance")
			_, err := integrationDB.Exec(`UPDATE payment_orders SET recharge_code=$2 WHERE id=$1`, orderID, code)
			require.NoError(t, err)
			quota, err := svc.Eligibility(context.Background(), userID)
			require.NoError(t, err)
			require.Equal(t, tc.want, quota.TotalRechargedCents)
		})
	}
}

func TestInvoiceFlowPaymentLinkedRedemptionCannotBypassOrderOwnership(t *testing.T) {
	svc := invoiceFlowService(t)
	userID := invoiceFlowUser(t)
	otherID := invoiceFlowUser(t)
	code := invoiceFlowRedeem(t, userID, "800", "balance", "used")
	orderID := invoiceFlowPayment(t, otherID, "800", "800", "800", "CNY", "REFUNDED", "balance")
	_, err := integrationDB.Exec(`UPDATE payment_orders SET recharge_code=$2 WHERE id=$1`, orderID, code)
	require.NoError(t, err)
	quota, err := svc.Eligibility(context.Background(), userID)
	require.NoError(t, err)
	require.Zero(t, quota.TotalRechargedCents)
}

func TestInvoiceFlowNegativeRedemptionsDeductFromCombinedQuotaAndClampAtZero(t *testing.T) {
	svc := invoiceFlowService(t)
	userID := invoiceFlowUser(t)
	invoiceFlowPayment(t, userID, "100", "120", "0", "CNY", "COMPLETED", "balance")
	invoiceFlowRedeem(t, userID, "200", "balance", "used")
	invoiceFlowRedeem(t, userID, "-20", "balance", "used")
	quota, err := svc.Eligibility(context.Background(), userID)
	require.NoError(t, err)
	require.Equal(t, int64(30000), quota.TotalRechargedCents)
	invoiceFlowRedeem(t, userID, "-301", "balance", "used")
	quota, err = svc.Eligibility(context.Background(), userID)
	require.NoError(t, err)
	require.Zero(t, quota.TotalRechargedCents)
	require.Zero(t, quota.AvailableAmountCents)
}

func TestInvoiceFlowRefundAndRedemptionsShareReservedQuota(t *testing.T) {
	svc := invoiceFlowService(t)
	ctx := context.Background()
	userID := invoiceFlowUser(t)
	orderID := invoiceFlowPayment(t, userID, "100", "120", "0", "CNY", "COMPLETED", "balance")
	code := invoiceFlowRedeem(t, userID, "120", "balance", "used")
	_, err := integrationDB.Exec(`UPDATE payment_orders SET recharge_code=$2 WHERE id=$1`, orderID, code)
	require.NoError(t, err)
	invoiceFlowRedeem(t, userID, "200", "balance", "used")
	_, err = svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.NoError(t, err)
	tx, err := testEntClient(t).Tx(ctx)
	require.NoError(t, err)
	defer tx.Rollback()
	order, err := tx.PaymentOrder.Get(ctx, orderID)
	require.NoError(t, err)
	repo := NewInvoiceRepository(integrationDB)
	require.ErrorIs(t, repo.BeforeRefund(ctx, tx.Client(), order, 20.01), service.ErrInvoiceRefund)
	require.NoError(t, repo.BeforeRefund(ctx, tx.Client(), order, 20))
	_, err = tx.PaymentOrder.UpdateOneID(orderID).SetRefundAmount(20).SetStatus("REFUNDING").Save(ctx)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	quota, err := svc.Eligibility(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, int64(30000), quota.TotalRechargedCents)
	require.Equal(t, int64(30000), quota.ReservedAmountCents)
	require.Zero(t, quota.AvailableAmountCents)
}

func TestInvoiceFlowHistoricalUsedCodesRetainQuotaAfterStatusChanges(t *testing.T) {
	svc := invoiceFlowService(t)
	userID := invoiceFlowUser(t)
	code := invoiceFlowRedeem(t, userID, "100", "balance", "used")
	_, err := integrationDB.Exec(`UPDATE redeem_codes SET status='expired' WHERE code=$1`, code)
	require.NoError(t, err)
	code = invoiceFlowRedeem(t, userID, "200", "balance", "used")
	_, err = integrationDB.Exec(`UPDATE redeem_codes SET used_at=NULL WHERE code=$1`, code)
	require.NoError(t, err)
	quota, err := svc.Eligibility(context.Background(), userID)
	require.NoError(t, err)
	require.Equal(t, int64(30000), quota.TotalRechargedCents)
}

func TestInvoiceFlowRefundGuardPreservesNegativeOtherSourceNet(t *testing.T) {
	svc := invoiceFlowService(t)
	ctx := context.Background()
	userID := invoiceFlowUser(t)
	orderID := invoiceFlowPayment(t, userID, "300", "320", "0", "CNY", "COMPLETED", "balance")
	invoiceFlowRedeem(t, userID, "-10", "balance", "used")
	_, err := svc.Create(ctx, userID, invoiceFlowInput(30000))
	require.NoError(t, err)
	tx, err := testEntClient(t).Tx(ctx)
	require.NoError(t, err)
	defer tx.Rollback()
	order, err := tx.PaymentOrder.Get(ctx, orderID)
	require.NoError(t, err)
	repo := NewInvoiceRepository(integrationDB)
	// Excluding this order leaves a negative net; clamping that subtotal would
	// incorrectly allow 20 units to be refunded behind a 300-unit reservation.
	require.ErrorIs(t, repo.BeforeRefund(ctx, tx.Client(), order, 20), service.ErrInvoiceRefund)
	require.ErrorIs(t, repo.BeforeRefund(ctx, tx.Client(), order, 10.01), service.ErrInvoiceRefund)
	require.NoError(t, repo.BeforeRefund(ctx, tx.Client(), order, 10))
}
