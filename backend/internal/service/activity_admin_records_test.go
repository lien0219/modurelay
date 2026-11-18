package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type activityRecordsStub struct {
	ActivityRepository
	filter         ActivityAdminRecordFilter
	calls          int
	rechargeFilter ActivityAdminRechargeFilter
}

func (s *activityRecordsStub) ListAdminRecords(_ context.Context, filter ActivityAdminRecordFilter, _ time.Time) (*ActivityAdminRecordPage, error) {
	s.calls++
	s.filter = filter
	return &ActivityAdminRecordPage{Items: []ActivityAdminRecord{}, Total: 0, Page: filter.Page, PageSize: filter.PageSize}, nil
}

func (s *activityRecordsStub) GetAdminRecord(_ context.Context, kind string, id int64, _ time.Time) (*ActivityAdminRecord, error) {
	s.calls++
	return &ActivityAdminRecord{ID: id, Kind: kind}, nil
}

func (s *activityRecordsStub) ListAdminRecordRecharges(_ context.Context, _ string, _ int64, filter ActivityAdminRechargeFilter) (*ActivityAdminRechargePage, error) {
	s.calls++
	s.rechargeFilter = filter
	return &ActivityAdminRechargePage{Items: []ActivityAdminRecharge{}, Page: filter.Page, PageSize: filter.PageSize}, nil
}

func TestActivityAdminRecordsValidatesFiltersBeforeQuery(t *testing.T) {
	now := time.Now()
	for _, filter := range []ActivityAdminRecordFilter{
		{Kind: "all"}, {Kind: "lottery", Page: -1}, {Kind: "lottery", PageSize: 101},
		{Kind: "benefit", ActivityID: -1}, {Kind: "benefit", MinAmount: "-1"},
		{Kind: "benefit", MinAmount: "NaN"}, {Kind: "benefit", MinAmount: "2", MaxAmount: "1"},
		{Kind: "lottery", MinAmount: "1e1000000000"},
		{Kind: "lottery", MinAmount: "1e-999999999"},
		{Kind: "lottery", MinAmount: "999999999999999999999999999999999999999"},
		{Kind: "lottery", StartTime: &now, EndTime: &now},
		{Kind: "lottery", RechargeSource: "other"}, {Kind: "lottery", UserStatus: "deleted"},
		{Kind: "benefit", RewardResult: "negative"}, {Kind: "lottery", SortBy: "id desc; --"},
		{Kind: "benefit", SortOrder: "descending"}, {Kind: "lottery", MinTotalRecharged: "0.000000001"},
		{Kind: "lottery", MinTotalRecharged: "3", MaxTotalRecharged: "2"},
	} {
		stub := &activityRecordsStub{}
		_, err := NewActivityService(stub, nil, nil, nil).AdminRecords(context.Background(), filter)
		require.ErrorIs(t, err, ErrActivityRequestInvalid)
		require.Zero(t, stub.calls)
	}
}

func TestActivityAdminRecordsNormalizesPagingAndDetail(t *testing.T) {
	stub := &activityRecordsStub{}
	svc := NewActivityService(stub, nil, nil, nil)
	page, err := svc.AdminRecords(context.Background(), ActivityAdminRecordFilter{Kind: "lottery", Search: "  person@example.test  "})
	require.NoError(t, err)
	require.Equal(t, 1, page.Page)
	require.Equal(t, 20, page.PageSize)
	require.Equal(t, "person@example.test", stub.filter.Search)
	require.Equal(t, "created_at", stub.filter.SortBy)
	require.Equal(t, "desc", stub.filter.SortOrder)
	row, err := svc.AdminRecordDetail(context.Background(), "benefit", 42)
	require.NoError(t, err)
	require.Equal(t, int64(42), row.ID)
	_, err = svc.AdminRecordDetail(context.Background(), "benefit", 0)
	require.ErrorIs(t, err, ErrActivityRequestInvalid)
}

func TestActivityAdminRechargesValidatesSourceAndBoundedPagination(t *testing.T) {
	for _, filter := range []ActivityAdminRechargeFilter{
		{Source: ""}, {Source: "both"}, {Source: "platform", Page: -1}, {Source: "redeem", Page: 1_000_001},
		{Source: "platform", PageSize: 101}, {Source: "redeem", PageSize: -1},
	} {
		stub := &activityRecordsStub{}
		_, err := NewActivityService(stub, nil, nil, nil).AdminRecordRecharges(context.Background(), "lottery", 1, filter)
		require.ErrorIs(t, err, ErrActivityRequestInvalid)
		require.Zero(t, stub.calls)
	}
	stub := &activityRecordsStub{}
	svc := NewActivityService(stub, nil, nil, nil)
	page, err := svc.AdminRecordRecharges(context.Background(), "benefit", 42, ActivityAdminRechargeFilter{Source: "redeem"})
	require.NoError(t, err)
	require.Equal(t, 1, page.Page)
	require.Equal(t, 20, page.PageSize)
	require.Equal(t, "redeem", stub.rechargeFilter.Source)
	for _, kind := range []string{"all", ""} {
		_, err = svc.AdminRecordRecharges(context.Background(), kind, 42, ActivityAdminRechargeFilter{Source: "redeem"})
		require.ErrorIs(t, err, ErrActivityRequestInvalid)
	}
	_, err = svc.AdminRecordRecharges(context.Background(), "benefit", 0, ActivityAdminRechargeFilter{Source: "redeem"})
	require.ErrorIs(t, err, ErrActivityRequestInvalid)
}
