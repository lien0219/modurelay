//go:build integration

package repository

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func invoiceProtectionCode(t *testing.T, userID int64, value float64, codeType, status string, used bool) *dbent.RedeemCode {
	t.Helper()
	builder := testEntClient(t).RedeemCode.Create().
		SetCode(fmt.Sprintf("guard-%d", time.Now().UnixNano())).
		SetType(codeType).SetValue(value).SetStatus(status)
	if used {
		builder.SetUsedBy(userID).SetUsedAt(time.Now())
	}
	code, err := builder.Save(context.Background())
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := integrationDB.Exec(`DELETE FROM redeem_codes WHERE id=$1`, code.ID)
		require.NoError(t, err)
	})
	return code
}

func TestRedeemInvoiceProtectionDeletePreservesFinancialSources(t *testing.T) {
	userID := invoiceFlowUser(t)
	repo := NewRedeemCodeRepository(testEntClient(t))
	for _, status := range []string{service.StatusUsed, service.StatusExpired, service.StatusUnused} {
		t.Run(status, func(t *testing.T) {
			code := invoiceProtectionCode(t, userID, 800, service.RedeemTypeBalance, status, true)
			err := repo.Delete(context.Background(), code.ID)
			require.Equal(t, "REDEEM_CODE_DELETE_USED", infraerrors.Reason(err))
			_, err = repo.GetByID(context.Background(), code.ID)
			require.NoError(t, err, "deleting a used balance code would erase invoice quota")
		})
	}
	unused := invoiceProtectionCode(t, userID, 800, service.RedeemTypeBalance, service.StatusUnused, false)
	require.NoError(t, repo.Delete(context.Background(), unused.ID))
	concurrency := invoiceProtectionCode(t, userID, 5, service.RedeemTypeConcurrency, service.StatusUsed, true)
	require.NoError(t, repo.Delete(context.Background(), concurrency.ID), "non-balance deletion semantics remain unchanged")
	require.NoError(t, repo.Delete(context.Background(), unused.ID), "missing code deletion remains idempotent")
}

func TestRedeemInvoiceProtectionHistoricalUseCannotBeReset(t *testing.T) {
	userID := invoiceFlowUser(t)
	repo := NewRedeemCodeRepository(testEntClient(t))
	code := invoiceProtectionCode(t, userID, 800, service.RedeemTypeBalance, service.StatusExpired, true)
	unused := service.StatusUnused
	_, err := repo.BatchUpdate(context.Background(), []int64{code.ID}, service.RedeemCodeBatchUpdateFields{Status: &unused})
	require.ErrorIs(t, err, service.ErrRedeemCodeUsed)
	got, err := repo.GetByID(context.Background(), code.ID)
	require.NoError(t, err)
	require.Equal(t, service.StatusExpired, got.Status)

	// A pre-existing reset must not let the user redeem the same financial source again.
	_, err = integrationDB.Exec(`UPDATE redeem_codes SET status='unused' WHERE id=$1`, code.ID)
	require.NoError(t, err)
	require.ErrorIs(t, repo.Use(context.Background(), code.ID, userID), service.ErrRedeemCodeUsed)
}

func TestRedeemInvoiceProtectionStaleExpiryCannotEraseRedemption(t *testing.T) {
	userID := invoiceFlowUser(t)
	code := invoiceProtectionCode(t, userID, 800, service.RedeemTypeBalance, service.StatusUnused, false)
	repo := NewRedeemCodeRepository(testEntClient(t))
	stale, err := repo.GetByID(context.Background(), code.ID)
	require.NoError(t, err)
	require.NoError(t, repo.Use(context.Background(), code.ID, userID))
	// Admin expiry fetched the code before the redemption committed.
	stale.Status = service.StatusExpired
	require.ErrorIs(t, repo.Update(context.Background(), stale), service.ErrRedeemCodeUsed)
	got, err := repo.GetByID(context.Background(), code.ID)
	require.NoError(t, err)
	require.Equal(t, service.StatusUsed, got.Status)
	require.NotNil(t, got.UsedBy)
	require.Equal(t, userID, *got.UsedBy)
	require.NotNil(t, got.UsedAt)

	// Expiry from a current record can retain the existing source markers.
	got.Status = service.StatusExpired
	require.NoError(t, repo.Update(context.Background(), got))
	funds, err := NewInvoiceRepository(integrationDB).Eligibility(context.Background(), userID)
	require.NoError(t, err)
	require.Equal(t, int64(80000), funds.TotalRechargedCents)
}

func TestRedeemInvoiceProtectionDeleteRacingUseKeepsSource(t *testing.T) {
	userID := invoiceFlowUser(t)
	code := invoiceProtectionCode(t, userID, 800, service.RedeemTypeBalance, service.StatusUnused, false)
	client := dbent.NewClient(dbent.Driver(testEntClient(t).Driver()))
	deleting := make(chan struct{})
	proceed := make(chan struct{})
	client.RedeemCode.Use(func(next dbent.Mutator) dbent.Mutator {
		return dbent.MutateFunc(func(ctx context.Context, m dbent.Mutation) (dbent.Value, error) {
			close(deleting)
			select {
			case <-proceed:
				return next.Mutate(ctx, m)
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	results := make(chan error, 1)
	go func() { results <- NewRedeemCodeRepository(client).Delete(ctx, code.ID) }()
	select {
	case <-deleting:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	err := NewRedeemCodeRepository(testEntClient(t)).Use(ctx, code.ID, userID)
	close(proceed)
	require.NoError(t, err)
	require.Equal(t, "REDEEM_CODE_DELETE_USED", infraerrors.Reason(<-results))
	got, err := testEntClient(t).RedeemCode.Get(ctx, code.ID)
	require.NoError(t, err)
	require.Equal(t, service.StatusUsed, got.Status)
}

func TestRedeemInvoiceProtectionBatchResetRacingUseRollsBack(t *testing.T) {
	userID := invoiceFlowUser(t)
	code := invoiceProtectionCode(t, userID, 800, service.RedeemTypeBalance, service.StatusUnused, false)
	other := invoiceProtectionCode(t, userID, 50, service.RedeemTypeBalance, service.StatusUnused, false)
	// Share the driver without closing it; hooks belong only to this dedicated client.
	client := dbent.NewClient(dbent.Driver(testEntClient(t).Driver()))
	mutating := make(chan struct{})
	proceed := make(chan struct{})
	client.RedeemCode.Use(func(next dbent.Mutator) dbent.Mutator {
		return dbent.MutateFunc(func(ctx context.Context, m dbent.Mutation) (dbent.Value, error) {
			close(mutating)
			select {
			case <-proceed:
				return next.Mutate(ctx, m)
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	results := make(chan error, 1)
	go func() {
		disabled := service.StatusDisabled
		_, err := NewRedeemCodeRepository(client).BatchUpdate(ctx, []int64{code.ID, other.ID}, service.RedeemCodeBatchUpdateFields{Status: &disabled})
		results <- err
	}()
	select {
	case <-mutating:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	err := NewRedeemCodeRepository(testEntClient(t)).Use(ctx, code.ID, userID)
	close(proceed)
	require.NoError(t, err)
	require.ErrorIs(t, <-results, service.ErrRedeemCodeUsed)
	got, err := testEntClient(t).RedeemCode.Get(ctx, code.ID)
	require.NoError(t, err)
	require.Equal(t, service.StatusUsed, got.Status)
	unchanged, err := testEntClient(t).RedeemCode.Get(ctx, other.ID)
	require.NoError(t, err)
	require.Equal(t, service.StatusUnused, unchanged.Status, "a mixed batch must roll back every row")
}

func TestRedeemInvoiceProtectionNegativeUseCannotConsumeReservedQuota(t *testing.T) {
	svc := invoiceFlowService(t)
	userID := invoiceFlowUser(t)
	invoiceFlowPayment(t, userID, "600", "600", "0", "CNY", "COMPLETED", "balance")
	_, err := svc.Create(context.Background(), userID, invoiceFlowInput(60000))
	require.NoError(t, err)
	for _, existingTx := range []bool{false, true} {
		t.Run(fmt.Sprintf("existing_tx_%t", existingTx), func(t *testing.T) {
			code := invoiceProtectionCode(t, userID, -100, service.RedeemTypeBalance, service.StatusUnused, false)
			ctx := context.Background()
			if existingTx {
				tx := testEntTx(t)
				ctx = dbent.NewTxContext(ctx, tx)
				err = NewRedeemCodeRepository(testEntClient(t)).Use(ctx, code.ID, userID)
				require.NoError(t, tx.Rollback())
			} else {
				err = NewRedeemCodeRepository(testEntClient(t)).Use(ctx, code.ID, userID)
			}
			require.ErrorIs(t, err, service.ErrInvoiceRefund)
			got, err := testEntClient(t).RedeemCode.Get(context.Background(), code.ID)
			require.NoError(t, err)
			require.Equal(t, service.StatusUnused, got.Status)
			require.Nil(t, got.UsedBy)
			require.Nil(t, got.UsedAt)
		})
	}
}

func TestRedeemInvoiceProtectionNegativeUseWithinAvailableQuotaCommits(t *testing.T) {
	svc := invoiceFlowService(t)
	for _, existingTx := range []bool{false, true} {
		t.Run(fmt.Sprintf("existing_tx_%t", existingTx), func(t *testing.T) {
			userID := invoiceFlowUser(t)
			invoiceFlowPayment(t, userID, "600", "600", "0", "CNY", "COMPLETED", "balance")
			_, err := svc.Create(context.Background(), userID, invoiceFlowInput(50000))
			require.NoError(t, err)
			code := invoiceProtectionCode(t, userID, -100, service.RedeemTypeBalance, service.StatusUnused, false)
			ctx := context.Background()
			if existingTx {
				tx := testEntTx(t)
				ctx = dbent.NewTxContext(ctx, tx)
				require.NoError(t, NewRedeemCodeRepository(testEntClient(t)).Use(ctx, code.ID, userID))
				require.NoError(t, NewUserRepository(testEntClient(t), nil).(*userRepository).ApplyRedeemBalanceAdjustment(ctx, userID, -100))
				require.NoError(t, tx.Commit())
			} else {
				require.NoError(t, NewRedeemCodeRepository(testEntClient(t)).Use(ctx, code.ID, userID))
			}
			funds, err := svc.Eligibility(context.Background(), userID)
			require.NoError(t, err)
			require.Equal(t, int64(50000), funds.TotalRechargedCents)
			require.Equal(t, int64(50000), funds.ReservedAmountCents)
			require.Zero(t, funds.AvailableAmountCents)
		})
	}
}

func TestRedeemInvoiceProtectionNegativeUseAndReservationSerialize(t *testing.T) {
	svc := invoiceFlowService(t)
	for range 4 {
		userID := invoiceFlowUser(t)
		invoiceFlowPayment(t, userID, "600", "600", "0", "CNY", "COMPLETED", "balance")
		code := invoiceProtectionCode(t, userID, -100, service.RedeemTypeBalance, service.StatusUnused, false)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		start := make(chan struct{})
		results := make(chan error, 2)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, err := svc.Create(ctx, userID, invoiceFlowInput(60000))
			results <- err
		}()
		go func() {
			defer wg.Done()
			<-start
			results <- NewRedeemCodeRepository(testEntClient(t)).Use(ctx, code.ID, userID)
		}()
		close(start)
		wg.Wait()
		cancel()
		close(results)
		succeeded := 0
		for err := range results {
			if err == nil {
				succeeded++
			} else {
				require.True(t, infraerrors.Reason(err) == "INVOICE_REFUND_CONFLICT" || infraerrors.Reason(err) == "INVOICE_INSUFFICIENT_AMOUNT", "%v", err)
			}
		}
		require.Equal(t, 1, succeeded, "negative redemption and full reservation cannot both consume the same quota")
	}
}
