package order_service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/shopspring/decimal"
	"slices"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/stores/sqlx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	escrowrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/escrow_record"
	kycrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/kyc"
	listingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/listing"
	orderrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order"
	orderstatuslogrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_status_log"
	ordersuspensionrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/order_suspension"
	paymentrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/payment_method"
	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	walletrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/wallet"
	apierrors "p2p-exchange/internal/errors"
)

// errInjected 為故障注入回傳的錯誤，用來模擬資料庫在任一步失敗。
var errInjected = errors.New("injected failure")

// errOutsideTx 代表 repository 的 InTx 方法收到的不是交易 session（呼叫端在交易外執行了寫入）。
var errOutsideTx = errors.New("called outside transaction")

type walletKey struct {
	userID   int64
	currency string
}

type balance struct {
	available, frozen decimal.Decimal
}

func (b balance) equals(o balance) bool {
	return b.available.Equal(o.available) && b.frozen.Equal(o.frozen)
}

// toDecimal 把測試用的數值字面量轉成 decimal；測試輸入以 float64 字面量書寫較易閱讀，正式程式碼不使用 float64。
func toDecimal(v float64) decimal.Decimal {
	return decimal.NewFromFloat(v)
}

// ledgerState 是會隨交易回滾的資料狀態，模擬資料庫內容。
type ledgerState struct {
	listing     entity.Listing
	orders      map[int64]entity.Order
	nextOrderID int64
	wallets     map[walletKey]balance
	escrows     []escrowrepo.EscrowRecord
	logs        []orderstatuslogrepo.OrderStatusLog
	// cancelledBy 訂單 id 對應條件式 UPDATE 寫入的 cancelled_by_user_id。
	cancelledBy map[int64]int64
}

func (s ledgerState) clone() ledgerState {
	c := s
	c.orders = make(map[int64]entity.Order, len(s.orders))
	for k, v := range s.orders {
		c.orders[k] = v
	}
	c.wallets = make(map[walletKey]balance, len(s.wallets))
	for k, v := range s.wallets {
		c.wallets[k] = v
	}
	c.cancelledBy = make(map[int64]int64, len(s.cancelledBy))
	for k, v := range s.cancelledBy {
		c.cancelledBy[k] = v
	}
	c.escrows = append([]escrowrepo.EscrowRecord(nil), s.escrows...)
	c.logs = append([]orderstatuslogrepo.OrderStatusLog(nil), s.logs...)
	return c
}

// fakeStore 持有可回滾的 state，以及不隨交易回滾的觀測紀錄與故障注入設定。
type fakeStore struct {
	state ledgerState

	inTx       bool
	rollbacks  int
	calls      []string
	failStep   string
	publishLog []bool // 每次發布 NATS 時是否仍在交易內

	// forceOrderRows 不為 nil 時覆寫訂單條件式 UPDATE 的影響列數（模擬並發請求已先改變狀態）。
	forceOrderRows *int64
	// forceDeductRows 不為 nil 時覆寫 DeductAmountInTx 的影響列數。
	forceDeductRows *int64

	freezeAmounts   []string
	unfreezeAmounts []decimal.Decimal

	// ownerMerchantStatus 掛單擁有者的商家狀態（空字串代表不是商家）。
	ownerMerchantStatus string
}

func newFakeStore(listing entity.Listing) *fakeStore {
	return &fakeStore{state: ledgerState{
		listing:     listing,
		orders:      map[int64]entity.Order{},
		nextOrderID: testOrderID,
		wallets:     map[walletKey]balance{},
		cancelledBy: map[int64]int64{},
	}, ownerMerchantStatus: entity.MerchantStatusActive}
}

// step 記錄一次 repository 呼叫；若為指定的故障步驟則回傳 errInjected。
func (st *fakeStore) step(name string) error {
	st.calls = append(st.calls, name)
	if st.failStep == name {
		return errInjected
	}
	return nil
}

func (st *fakeStore) requireTx(session sqlx.Session) error {
	if _, ok := session.(fakeSession); !ok || !st.inTx {
		return errOutsideTx
	}
	return nil
}

func (st *fakeStore) wallet(userID int64) balance {
	return st.state.wallets[walletKey{userID, "USDT"}]
}

func (st *fakeStore) setWallet(userID int64, available, frozen float64) {
	st.state.wallets[walletKey{userID, "USDT"}] = balance{available: toDecimal(available), frozen: toDecimal(frozen)}
}

// totalUSDT 回傳所有錢包 available + frozen 的總和，用來驗證資金守恆。
func (st *fakeStore) totalUSDT() decimal.Decimal {
	sum := decimal.Zero
	for k, b := range st.state.wallets {
		if k.currency == "USDT" {
			sum = sum.Add(b.available).Add(b.frozen)
		}
	}
	return sum
}

func (st *fakeStore) hasCall(name string) bool {
	for _, c := range st.calls {
		if c == name {
			return true
		}
	}
	return false
}

// conditionalOrderUpdate 模擬 `UPDATE orders ... WHERE id = ? AND status = from`。
func (st *fakeStore) conditionalOrderUpdate(id int64, from, to string) int64 {
	if st.forceOrderRows != nil {
		return *st.forceOrderRows
	}
	o, ok := st.state.orders[id]
	if !ok || o.Status != from {
		return 0
	}
	o.Status = to
	st.state.orders[id] = o
	return 1
}

// fakeConn 只實作 TransactCtx：fn 失敗時把 state 還原成交易開始前的快照，模擬資料庫回滾。
// 其餘方法沿用內嵌的 nil 介面，走到未預期的路徑會直接 panic。
type fakeConn struct {
	sqlx.SqlConn
	store *fakeStore
}

func (c fakeConn) TransactCtx(ctx context.Context, fn func(context.Context, sqlx.Session) error) error {
	snapshot := c.store.state.clone()
	c.store.inTx = true
	err := fn(ctx, fakeSession{store: c.store})
	c.store.inTx = false
	if err != nil {
		c.store.state = snapshot
		c.store.rollbacks++
	}
	return err
}

// fakeSession 只實作 ExecCtx，供逾時消費者直接在 session 上執行的條件式 UPDATE 使用。
type fakeSession struct {
	sqlx.Session
	store *fakeStore
}

type fakeResult struct {
	rows int64
}

func (r fakeResult) LastInsertId() (int64, error) { return 0, nil }
func (r fakeResult) RowsAffected() (int64, error) { return r.rows, nil }

func (s fakeSession) ExecCtx(_ context.Context, query string, args ...any) (sql.Result, error) {
	q := strings.Join(strings.Fields(query), " ")
	if !strings.HasPrefix(q, "UPDATE orders SET status = 'timeout'") || !strings.Contains(q, "WHERE id = $1 AND status = 'matched'") {
		return nil, fmt.Errorf("unexpected exec: %s", q)
	}
	if err := s.store.step("updateOrder:matched->timeout"); err != nil {
		return nil, err
	}
	return fakeResult{rows: s.store.conditionalOrderUpdate(args[0].(int64), "matched", "timeout")}, nil
}

type fakeOrderRepo struct {
	orderrepo.OrderRepository
	store *fakeStore
}

func (r *fakeOrderRepo) FindByID(_ context.Context, id int64) (*entity.Order, error) {
	o, ok := r.store.state.orders[id]
	if !ok {
		return nil, sqlx.ErrNotFound
	}
	return &o, nil
}

// FindByIDForUpdateInTx 模擬鎖定訂單列：必須在交易內呼叫。
// FindExpired 回傳所有訂單，由 cancelExpiredOrder 的條件式 UPDATE 決定是否逾時，用來模擬查詢後狀態已改變的競速。
func (r *fakeOrderRepo) FindExpired(_ context.Context) ([]*entity.Order, error) {
	var out []*entity.Order
	for _, o := range r.store.state.orders {
		o := o
		out = append(out, &o)
	}
	return out, nil
}

func (r *fakeOrderRepo) FindByIDForUpdateInTx(_ context.Context, session sqlx.Session, id int64) (*entity.Order, error) {
	if err := r.store.requireTx(session); err != nil {
		return nil, err
	}
	if err := r.store.step("lockOrder"); err != nil {
		return nil, err
	}
	o, ok := r.store.state.orders[id]
	if !ok {
		return nil, sqlx.ErrNotFound
	}
	return &o, nil
}

func (r *fakeOrderRepo) CreateInTx(_ context.Context, session sqlx.Session, o *entity.Order) (int64, error) {
	if err := r.store.requireTx(session); err != nil {
		return 0, err
	}
	if err := r.store.step("createOrder"); err != nil {
		return 0, err
	}
	id := r.store.state.nextOrderID
	r.store.state.nextOrderID++
	stored := *o
	stored.ID = id
	r.store.state.orders[id] = stored
	return id, nil
}

func (r *fakeOrderRepo) UpdateStatus(_ context.Context, id int64, fromStatus, toStatus string, extras map[string]interface{}) (int64, error) {
	if err := r.store.step("updateOrder:" + fromStatus + "->" + toStatus); err != nil {
		return 0, err
	}
	n := r.store.conditionalOrderUpdate(id, fromStatus, toStatus)
	if n == 1 {
		o := r.store.state.orders[id]
		if paidAt, ok := extras["paid_at"].(time.Time); ok {
			o.PaidAt = &paidAt
		}
		if deadline, ok := extras["release_deadline"].(time.Time); ok {
			o.ReleaseDeadline = &deadline
		}
		r.store.state.orders[id] = o
	}
	return n, nil
}

func (r *fakeOrderRepo) UpdateStatusInTx(_ context.Context, session sqlx.Session, id int64, fromStatus, toStatus string, extras map[string]interface{}) (int64, error) {
	if err := r.store.requireTx(session); err != nil {
		return 0, err
	}
	if err := r.store.step("updateOrder:" + fromStatus + "->" + toStatus); err != nil {
		return 0, err
	}
	n := r.store.conditionalOrderUpdate(id, fromStatus, toStatus)
	if by, ok := extras["cancelled_by_user_id"].(int64); ok && n == 1 {
		r.store.state.cancelledBy[id] = by
	}
	if released, ok := extras["released_amount"].(decimal.NullDecimal); ok && n == 1 {
		o := r.store.state.orders[id]
		o.ReleasedAmount = released
		r.store.state.orders[id] = o
	}
	return n, nil
}

// isTaker 與正式查詢的吃單者定義一致：吃 sell 掛單者為買方，吃 buy 掛單者為賣方。
func isTaker(o entity.Order, userID int64) bool {
	return (o.ListingType == "sell" && o.BuyerID == userID) || (o.ListingType == "buy" && o.SellerID == userID)
}

func (r *fakeOrderRepo) CountActiveAsTakerInTx(_ context.Context, session sqlx.Session, userID int64) (int64, error) {
	if err := r.store.requireTx(session); err != nil {
		return 0, err
	}
	if err := r.store.step("countActive"); err != nil {
		return 0, err
	}
	var n int64
	for _, o := range r.store.state.orders {
		if isTaker(o, userID) && slices.Contains([]string{"matched", "paid", "releasing"}, o.Status) {
			n++
		}
	}
	return n, nil
}

// CountCancelledByTakerTodayInTx 假資料不區分日期：本人為吃單者且由本人取消或付款逾時的訂單都視為今日。
func (r *fakeOrderRepo) CountCancelledByTakerTodayInTx(_ context.Context, session sqlx.Session, userID int64) (int64, error) {
	if err := r.store.requireTx(session); err != nil {
		return 0, err
	}
	if err := r.store.step("countCancelled"); err != nil {
		return 0, err
	}
	var n int64
	for id, o := range r.store.state.orders {
		selfCancelled := o.Status == "cancelled" && r.store.state.cancelledBy[id] == userID
		if (selfCancelled || o.Status == "timeout") && isTaker(o, userID) {
			n++
		}
	}
	return n, nil
}

func (r *fakeOrderRepo) HasActiveOrdersByListingInTx(_ context.Context, session sqlx.Session, listingID int64) (bool, error) {
	if err := r.store.requireTx(session); err != nil {
		return false, err
	}
	if err := r.store.step("hasActiveOrders"); err != nil {
		return false, err
	}
	for _, o := range r.store.state.orders {
		if o.ListingID == listingID && (o.Status == "matched" || o.Status == "paid") {
			return true, nil
		}
	}
	return false, nil
}

// fakeListingRepo 刻意不實作 FindByID：建單與釋放若改用不加鎖的讀取會直接 panic。
type fakeListingRepo struct {
	listingrepo.ListingRepository
	store *fakeStore
}

func (r *fakeListingRepo) FindByIDForUpdateInTx(_ context.Context, session sqlx.Session, id int64) (*entity.Listing, error) {
	if err := r.store.requireTx(session); err != nil {
		return nil, err
	}
	if err := r.store.step("lockListing"); err != nil {
		return nil, err
	}
	if r.store.state.listing.ID != id {
		return nil, sqlx.ErrNotFound
	}
	l := r.store.state.listing
	return &l, nil
}

func (r *fakeListingRepo) FindOwnerMerchantStatusInTx(_ context.Context, session sqlx.Session, _ int64) (string, error) {
	if err := r.store.requireTx(session); err != nil {
		return "", err
	}
	if err := r.store.step("ownerMerchant"); err != nil {
		return "", err
	}
	return r.store.ownerMerchantStatus, nil
}

// CompleteIfDrainedInTx 模擬條件式完成：只在 active / paused 且剩餘量為 0 時轉為 completed。
func (r *fakeListingRepo) CompleteIfDrainedInTx(_ context.Context, session sqlx.Session, id int64) (int64, error) {
	if err := r.store.requireTx(session); err != nil {
		return 0, err
	}
	if err := r.store.step("completeListing"); err != nil {
		return 0, err
	}
	l := &r.store.state.listing
	if l.ID != id || !l.IsOpen() || !l.RemainingAmount.IsZero() {
		return 0, nil
	}
	l.Status = entity.ListingStatusCompleted
	return 1, nil
}

func (r *fakeListingRepo) DeductAmountInTx(_ context.Context, session sqlx.Session, id int64, amount decimal.Decimal) (int64, error) {
	if err := r.store.requireTx(session); err != nil {
		return 0, err
	}
	if err := r.store.step("deductListing"); err != nil {
		return 0, err
	}
	if r.store.forceDeductRows != nil {
		return *r.store.forceDeductRows, nil
	}
	l := &r.store.state.listing
	if l.ID != id || l.Status != "active" || l.RemainingAmount.LessThan(amount) {
		return 0, nil
	}
	l.RemainingAmount = l.RemainingAmount.Sub(amount)
	return 1, nil
}

func (r *fakeListingRepo) RestoreAmountInTx(_ context.Context, session sqlx.Session, id int64, amount decimal.Decimal) error {
	if err := r.store.requireTx(session); err != nil {
		return err
	}
	if err := r.store.step("restoreListing"); err != nil {
		return err
	}
	if r.store.state.listing.ID == id {
		r.store.state.listing.RemainingAmount = r.store.state.listing.RemainingAmount.Add(amount)
	}
	return nil
}

// fakeWalletRepo 以 decimal 模擬錢包：FreezeInTx 檢查可用餘額；UnfreezeInTx / TransferInTx
// 刻意不檢查凍結餘額（真實實作會以條件式 UPDATE 拒絕），讓訂單狀態守衛失效時
// 重複解凍會直接反映成負的凍結餘額，證明單元測試靠的是訂單層守衛而非錢包層。
type fakeWalletRepo struct {
	walletrepo.WalletRepository
	store *fakeStore
}

func (r *fakeWalletRepo) AcquireLocks(_ context.Context, _ []int64, _ string) (func(), error) {
	return func() {}, nil
}

func (r *fakeWalletRepo) FreezeInTx(_ context.Context, session sqlx.Session, userID int64, currency string, amount string, _ string) error {
	if err := r.store.requireTx(session); err != nil {
		return err
	}
	if err := r.store.step("freeze"); err != nil {
		return err
	}
	r.store.freezeAmounts = append(r.store.freezeAmounts, amount)
	amt, err := decimal.NewFromString(amount)
	if err != nil || !amt.IsPositive() {
		return apierrors.New(400, "invalid amount")
	}
	k := walletKey{userID, currency}
	b, ok := r.store.state.wallets[k]
	if !ok {
		return apierrors.New(400, "wallet not found for currency "+currency)
	}
	if b.available.LessThan(amt) {
		return apierrors.New(400, "insufficient balance")
	}
	b.available = b.available.Sub(amt)
	b.frozen = b.frozen.Add(amt)
	r.store.state.wallets[k] = b
	return nil
}

func (r *fakeWalletRepo) UnfreezeInTx(_ context.Context, session sqlx.Session, userID int64, currency string, amount decimal.Decimal, _ string) error {
	if err := r.store.requireTx(session); err != nil {
		return err
	}
	if err := r.store.step("unfreeze"); err != nil {
		return err
	}
	r.store.unfreezeAmounts = append(r.store.unfreezeAmounts, amount)
	k := walletKey{userID, currency}
	b := r.store.state.wallets[k]
	b.frozen = b.frozen.Sub(amount)
	b.available = b.available.Add(amount)
	r.store.state.wallets[k] = b
	return nil
}

func (r *fakeWalletRepo) TransferInTx(_ context.Context, session sqlx.Session, sellerID, buyerID int64, currency string, amount decimal.Decimal, _ string) error {
	if err := r.store.requireTx(session); err != nil {
		return err
	}
	if err := r.store.step("transfer"); err != nil {
		return err
	}
	sk, bk := walletKey{sellerID, currency}, walletKey{buyerID, currency}
	s := r.store.state.wallets[sk]
	s.frozen = s.frozen.Sub(amount)
	r.store.state.wallets[sk] = s
	b := r.store.state.wallets[bk]
	b.available = b.available.Add(amount)
	r.store.state.wallets[bk] = b
	return nil
}

type fakeEscrowRepo struct {
	escrowrepo.EscrowRepository
	store *fakeStore
}

func (r *fakeEscrowRepo) CreateInTx(_ context.Context, session sqlx.Session, rec *escrowrepo.EscrowRecord) error {
	if err := r.store.requireTx(session); err != nil {
		return err
	}
	if err := r.store.step("escrow"); err != nil {
		return err
	}
	r.store.state.escrows = append(r.store.state.escrows, *rec)
	return nil
}

type fakeStatusLogRepo struct {
	orderstatuslogrepo.OrderStatusLogRepository
	store *fakeStore
}

func (r *fakeStatusLogRepo) Append(_ context.Context, log *orderstatuslogrepo.OrderStatusLog) error {
	r.store.calls = append(r.store.calls, "statusLog")
	r.store.state.logs = append(r.store.state.logs, *log)
	return nil
}

func (r *fakeStatusLogRepo) AppendInTx(_ context.Context, session sqlx.Session, log *orderstatuslogrepo.OrderStatusLog) error {
	if err := r.store.requireTx(session); err != nil {
		return err
	}
	if err := r.store.step("statusLog"); err != nil {
		return err
	}
	r.store.state.logs = append(r.store.state.logs, *log)
	return nil
}

// fakePaymentRepo 走連線池（非交易 session）；在交易內被呼叫視為錯誤（會與交易搶連線池）。
type fakePaymentRepo struct {
	paymentrepo.PaymentMethodRepository
	store *fakeStore
	none  bool
}

func (r *fakePaymentRepo) FindByUserID(_ context.Context, userID int64) ([]*entity.PaymentMethod, error) {
	if r.store.inTx {
		return nil, errors.New("payment method lookup must not run inside the transaction")
	}
	if r.none {
		return nil, nil
	}
	return []*entity.PaymentMethod{{ID: 9, UserID: userID}}, nil
}

// fakePublisher 記錄每次發布時是否仍在交易內，用來驗證 NATS 只在交易提交後發布。
type fakePublisher struct {
	store *fakeStore
}

func (p fakePublisher) Publish(_ context.Context, _ string, _ []byte) error {
	p.store.publishLog = append(p.store.publishLog, p.store.inTx)
	return nil
}

func (p fakePublisher) PublishAsync(_ string, _ []byte) {
	p.store.publishLog = append(p.store.publishLog, p.store.inTx)
}

// fakeSuspensionRepo 暫停下單狀態：suspended 內的 user id 視為暫停中（值為原因），其餘為正常。
// 記錄每次查詢的 user id 順序（依 id 升冪去重，與正式 repository 一致）。
type fakeSuspensionRepo struct {
	ordersuspensionrepo.OrderSuspensionRepository
	store     *fakeStore
	suspended map[int64]string
	lookups   [][]int64
	// takerLocks 每次吃單鎖定時的吃單者 id（以 FOR NO KEY UPDATE 鎖定者）。
	takerLocks []int64
}

func (r *fakeSuspensionRepo) FindForShareInTx(_ context.Context, session sqlx.Session, userIDs ...int64) ([]entity.OrderSuspension, error) {
	if err := r.store.requireTx(session); err != nil {
		return nil, err
	}
	if err := r.store.step("suspensionCheck"); err != nil {
		return nil, err
	}
	ids := append([]int64(nil), userIDs...)
	slices.Sort(ids)
	ids = slices.Compact(ids)
	r.lookups = append(r.lookups, ids)
	out := make([]entity.OrderSuspension, 0, len(ids))
	for _, id := range ids {
		reason, suspended := r.suspended[id]
		out = append(out, entity.OrderSuspension{UserID: id, Suspended: suspended, Reason: reason})
	}
	return out, nil
}

// LockForTakeInTx 與 FindForShareInTx 記錄相同的查詢順序，另記錄以吃單者模式鎖定的 user id。
func (r *fakeSuspensionRepo) LockForTakeInTx(ctx context.Context, session sqlx.Session, takerID, ownerID int64) ([]entity.OrderSuspension, error) {
	r.takerLocks = append(r.takerLocks, takerID)
	return r.FindForShareInTx(ctx, session, takerID, ownerID)
}

// fakeKYCRepo 交易內的實名狀態：unverified 內的 user id 視為未通過，其餘視為已通過。
type fakeKYCRepo struct {
	kycrepo.KYCRepository
	store      *fakeStore
	unverified map[int64]bool
	lookups    []int64
}

func (r *fakeKYCRepo) IsVerifiedInTx(_ context.Context, session sqlx.Session, userID int64) (bool, error) {
	if err := r.store.requireTx(session); err != nil {
		return false, err
	}
	if err := r.store.step("kycCheck"); err != nil {
		return false, err
	}
	r.lookups = append(r.lookups, userID)
	return !r.unverified[userID], nil
}

// fakeSettingRepo 交易內讀取的系統設定；預設值寬鬆，不影響既有情境。
type fakeSettingRepo struct {
	systemsettingrepo.SystemSettingRepository
	store    *fakeStore
	settings entity.SystemSettings
	getErr   error
}

func permissiveSettings() entity.SystemSettings {
	return entity.SystemSettings{
		PaymentTimeLimitMinutes: 15,
		ReleaseTimeoutMinutes:   15,
		OrderMinFiat:            decimal.Zero,
		OrderMaxFiat:            decimal.NewFromInt(100_000_000),
		MaxActiveOrders:         100,
		MaxDailyCancellations:   100,
	}
}

// Get 交易外讀取（手動標記付款寫入放行期限）；getErr 模擬讀不到設定。
func (r *fakeSettingRepo) Get(context.Context) (*entity.SystemSettings, error) {
	if r.getErr != nil {
		return nil, r.getErr
	}
	s := r.settings
	return &s, nil
}

func (r *fakeSettingRepo) GetInTx(_ context.Context, session sqlx.Session) (*entity.SystemSettings, error) {
	if err := r.store.requireTx(session); err != nil {
		return nil, err
	}
	if err := r.store.step("settings"); err != nil {
		return nil, err
	}
	s := r.settings
	return &s, nil
}
