package walletrepo

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/infra/rdb"
	"p2p-exchange/internal/money"
)

const (
	// walletLockTTL 持有 Redis 錢包鎖的上限。
	walletLockTTL         = 10 * time.Second
	defaultLedgerPageSize = 20

	// defaultWithdrawLedgerType DeductFrozenBalance 的固定帳本類型（維持既有行為不變）。
	defaultWithdrawLedgerType = "withdraw"

	// ledgerTypeCryptoWithdraw 鏈上提幣送出金額的帳本類型；ledgerTypeFeeDeduct 平台手續費的帳本類型；
	// ledgerTypeNetworkFeeDeduct 鏈上網路費的帳本類型。
	ledgerTypeCryptoWithdraw   = "crypto_withdraw"
	ledgerTypeFeeDeduct        = "fee_deduct"
	ledgerTypeNetworkFeeDeduct = "network_fee_deduct"
)

type walletRow struct {
	ID               int64  `db:"id"`
	UserID           int64  `db:"user_id"`
	Currency         string `db:"currency"`
	AvailableBalance string `db:"available_balance"`
	FrozenBalance    string `db:"frozen_balance"`
}

// 帳本來源（ref_order_no）的約定：鎖定額度的來源以「流水類型 + ref 前綴」分辨，不另設欄位。
//   - 掛單造成的 freeze / unfreeze：ListingRef(listingID)，即 "L{listingID}"。
//   - 訂單造成的 freeze / unfreeze / transfer_out / transfer_in：訂單編號 orderNo。
//   - 鏈上 USDT 提幣造成的 freeze / unfreeze / crypto_withdraw / fee_deduct / network_fee_deduct：提幣訂單編號（"CW" 開頭）。
//   - 法幣提領造成的 freeze / unfreeze：空字串，寫入時存為 NULL（維持法幣提領流水既有行為）。
type WalletRepository interface {
	// FreezeInTx 把可用額度轉入鎖定額度並寫 type='freeze' 帳本（ref_order_no 為 refOrderNo），
	// 在呼叫端傳入的交易 session 內執行，讓「鎖定 + 建立單據」是同一個原子交易。
	// 不自行取 Redis 鎖：需要鎖時由呼叫端負責；餘額檢查由 SELECT ... FOR UPDATE 的列鎖保證原子性。
	FreezeInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount string, refOrderNo string) error
	// UnfreezeInTx 把鎖定額度退回可用額度並寫 type='unfreeze' 帳本（ref_order_no 為 refOrderNo）。
	// 以條件式 UPDATE（frozen_balance >= amount）檢查，鎖定額度不足時回傳 400，呼叫端的整筆交易必須回滾。
	UnfreezeInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount decimal.Decimal, refOrderNo string) error
	// ForceUnfreezeInTx 把最多 amount 的鎖定額度退回可用額度並寫 type='unfreeze' 帳本。
	// 與 UnfreezeInTx 不同：鎖定額度不足時只退回現有鎖定（不回錯誤），帳本記錄實際退回金額。
	// 供後台強制操作使用；若鎖定額度已為 0 則不寫帳本、直接回傳 nil。
	ForceUnfreezeInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount decimal.Decimal, refOrderNo string) error
	// TransferInTx 自賣方鎖定額度扣除 amount 並轉入買方可用額度，兩筆帳本的 ref_order_no 皆為 orderNo。
	// 先以條件式 UPDATE 扣賣方鎖定額度，成功後才入帳買方；不足時回傳 400，呼叫端的整筆交易必須回滾。
	TransferInTx(ctx context.Context, session sqlx.Session, sellerID, buyerID int64, currency string, amount decimal.Decimal, orderNo string) error
	AcquireLocks(ctx context.Context, userIDs []int64, currency string) (unlock func(), err error)
	// LockInTx 在呼叫端傳入的交易 session 內以 SELECT ... FOR UPDATE 鎖定使用者指定幣別的錢包列，不異動餘額；
	// 錢包不存在時回傳 400。用於需要在同一交易內先序列化同一錢包、再讀取其他資料的流程。
	LockInTx(ctx context.Context, session sqlx.Session, userID int64, currency string) error
	// DeductFrozenForWithdrawalInTx 鏈上提幣完成時自鎖定額度扣除 receive + fee + networkFee，並寫最多三筆帳本：
	// type='crypto_withdraw'（-receive）、type='fee_deduct'（-fee，fee 為 0 時不寫）、
	// type='network_fee_deduct'（-networkFee，networkFee 為 0 時不寫），
	// 每筆的 ref_order_no 皆為 refOrderNo、tx_hash 皆為 txHash，balance_after 為各自異動後的鎖定額度。
	// fee 與 networkFee 為負或超出可儲存範圍時回傳 400，不異動任何資料。
	// 每一筆都以條件式 UPDATE（frozen_balance >= 金額）扣除，不足時回傳 400，呼叫端的整筆交易必須回滾。
	// 不自行取 Redis 鎖：需要鎖時由呼叫端負責；餘額檢查由 SELECT ... FOR UPDATE 的列鎖保證原子性。
	DeductFrozenForWithdrawalInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, receive, fee, networkFee decimal.Decimal, refOrderNo, txHash string) error
	// LockIncreaseInTx 只增加鎖定額度（可用額度不變），寫一筆 amount=+amount、balance_after=異動後鎖定額度的帳本。
	// 用於尚未收款的信用卡充值訂單：鎖定的數量不可用於掛單、訂單或提幣。
	// 錢包不存在時回傳 400；呼叫端須先建立錢包列。不自行取 Redis 鎖，以 SELECT ... FOR UPDATE 的列鎖序列化。
	LockIncreaseInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount decimal.Decimal, ledgerType, refOrderNo string) error
	// LockReleaseInTx 只減少鎖定額度（不增加可用額度），寫一筆 amount=-amount、balance_after=異動後鎖定額度的帳本。
	// 以條件式 UPDATE（frozen_balance >= amount）扣除，不足時回傳 400，呼叫端的整筆交易必須回滾。
	// 與 UnfreezeInTx 不同：被移除的鎖定不會轉回可用額度。
	LockReleaseInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount decimal.Decimal, ledgerType, refOrderNo string) error

	// FindByUserID 查詢使用者所有幣種的錢包，依幣別排序。
	FindByUserID(ctx context.Context, userID int64) ([]*entity.Wallet, error)
	// FindOne 查詢使用者指定幣別的錢包（純讀，不加鎖）；查無資料時回傳 sqlx.ErrNotFound，
	// 由呼叫端決定要轉成 404 或其他語意。
	FindOne(ctx context.Context, userID int64, currency string) (*entity.Wallet, error)
	// ListLedgers 分頁查詢指定錢包的帳本流水，並回傳符合條件的總筆數。
	ListLedgers(ctx context.Context, walletID int64, limit, offset int) ([]*entity.WalletLedger, int64, error)
	// ListLedgersFiltered 同 ListLedgers，另可依分類（category）與關聯單號前綴（refPrefix）篩選，空字串為不篩選；
	// category 不在 LedgerCategories 內時回傳 ErrUnknownLedgerCategory。
	ListLedgersFiltered(ctx context.Context, walletID int64, filter LedgerFilter, limit, offset int) ([]*entity.WalletLedger, int64, error)
	// ListLedgersForAdmin 營運帳務流水：跨錢包、時間新到舊，含錢包所屬使用者（商家為商戶名稱）；filter 的空字串為不篩選。
	ListLedgersForAdmin(ctx context.Context, filter AdminLedgerFilter, limit, offset int64) ([]*entity.WalletLedgerAdminRow, error)
	// CountLedgersForAdmin 回傳營運帳務流水在該篩選下的總筆數。
	CountLedgersForAdmin(ctx context.Context, filter AdminLedgerFilter) (int64, error)
	// CountLedgersByTypeForAdmin 營運帳務流水依類型的筆數（鍵為 wallet_ledgers.type，沒有資料的類型不在結果內）；
	// 只套用關聯單號前綴，不套用類型篩選。
	CountLedgersByTypeForAdmin(ctx context.Context, refPrefix string) (map[string]int64, error)
	// Deposit 將金額入帳到 available_balance（錢包不存在則建立），並寫入 type='deposit' 帳本，
	// 回傳異動後的可用餘額與凍結餘額。
	Deposit(ctx context.Context, userID int64, currency string, amount string) (availableBalance string, frozenBalance string, err error)
	// DepositWithLedgerType 同 Deposit，但可指定帳本類型（crypto_deposit / fiat_deposit）與關聯單號。
	DepositWithLedgerType(ctx context.Context, userID int64, currency string, amount string, ledgerType string, refOrderNo string) error
	// DepositWithLedgerTypeInTx 與 DepositWithLedgerType 相同，但在呼叫端傳入的交易 session 內執行，
	// 讓「狀態轉換 + 入帳」可以是同一個原子交易（例如鏈上充值確認）。
	// 不自行取 Redis 鎖（比照 UnfreezeInTx / TransferInTx）：需要鎖時由呼叫端負責。
	DepositWithLedgerTypeInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount string, ledgerType string, refOrderNo string) error
	// DepositWithTxHashInTx 與 DepositWithLedgerTypeInTx 相同（金額守衛、交易與鎖定語意皆不變），
	// 另在帳本寫入鏈上交易雜湊 txHash，供鏈上充值由帳本追溯到交易。
	DepositWithTxHashInTx(ctx context.Context, session sqlx.Session, userID int64, currency, amount, ledgerType, refOrderNo, txHash string) error
	// DeductFrozenBalance 自 frozen_balance 扣除金額（提領確認），凍結餘額不足時回傳 400，
	// 帳本類型固定為 'withdraw'。
	DeductFrozenBalance(ctx context.Context, userID int64, currency string, amount string) error
	// DeductFrozenBalanceWithLedgerTypeInTx 與 DeductFrozenBalance 相同的守衛
	// （frozen_balance >= amount 條件式 UPDATE + RowsAffected 檢查），但可指定帳本類型
	// （crypto_withdraw / fiat_withdraw）並在呼叫端傳入的交易 session 內執行，
	// 讓「提領狀態轉換 + 扣款」可以是同一個原子交易。
	// 不自行取 Redis 鎖（比照 UnfreezeInTx / TransferInTx）：需要鎖時由呼叫端負責；
	// 餘額檢查本身由 SELECT ... FOR UPDATE 的列鎖保證原子性。
	DeductFrozenBalanceWithLedgerTypeInTx(ctx context.Context, session sqlx.Session, userID int64, currency, amount, ledgerType string) error
	// UnfreezeBalance 將凍結金額退回 available_balance（提領失敗/駁回），凍結餘額不足時回傳 400。
	UnfreezeBalance(ctx context.Context, userID int64, currency string, amount string) error
	// UnfreezeBalanceInTx 與 UnfreezeBalance 相同的守衛
	// （frozen_balance >= amount 條件式 UPDATE + RowsAffected 檢查、type='unfreeze' 帳本），
	// 但在呼叫端傳入的交易 session 內執行，讓「提領駁回的狀態轉換 + 解凍」可以是同一個原子交易。
	// 金額為字串（與 fiat_withdrawals.amount 一致），有別於給 order escrow 用的 decimal 版 UnfreezeInTx。
	// 不自行取 Redis 鎖（比照 UnfreezeInTx / TransferInTx）：需要鎖時由呼叫端負責；
	// 餘額檢查本身由 SELECT ... FOR UPDATE 的列鎖保證原子性。
	UnfreezeBalanceInTx(ctx context.Context, session sqlx.Session, userID int64, currency, amount string) error
	// SumCurrencyBalance 回傳該幣別所有使用者的 available_balance + frozen_balance 總和。
	SumCurrencyBalance(ctx context.Context, currency string) (string, error)
	// CreateEmpty 為新註冊的使用者建立餘額為零的錢包。
	//
	// 刻意不共用 Deposit / DepositWithLedgerType：那些方法的 validateAmount 會拒絕零與負數金額，
	// 那道防線是為了擋「用負數金額繞過餘額檢查」，與這裡「建立一個餘額本來就是 0 的新錢包」語意不同。
	// 本方法不異動任何既有餘額、不寫帳本，因此也不需要取 Redis 鎖
	// （新帳號的錢包在建立當下不可能有其他交易競爭）。
	CreateEmpty(ctx context.Context, userID int64, currency string) error
	// CreateEmptyInTx 在呼叫端傳入的交易 session 內建立餘額為零的錢包；已存在時不做任何事（ON CONFLICT DO NOTHING），
	// 不異動既有餘額、不寫帳本。
	CreateEmptyInTx(ctx context.Context, session sqlx.Session, userID int64, currency string) error
	// FindUSDTLockBreakdown 以一次查詢依來源拆分 userID 的 USDT 鎖定額度（不從帳本反推），見 LockBreakdown。
	FindUSDTLockBreakdown(ctx context.Context, userID int64) (*LockBreakdown, error)
	// OrderOwnerMerchantNames 以一次查詢回傳訂單編號對應的掛單擁有者目前商家名稱；
	// 訂單不存在或擁有者不是商家時不在結果內（不回退成使用者名稱或手機號碼）。
	OrderOwnerMerchantNames(ctx context.Context, orderNos []string) (map[string]string, error)
}

type walletRepository struct {
	db  sqlx.SqlConn
	rdb *rdb.Client
}

func New(db sqlx.SqlConn, rdb *rdb.Client) WalletRepository {
	return &walletRepository{db: db, rdb: rdb}
}

func walletLockKey(userID int64, currency string) string {
	return fmt.Sprintf("lock:wallet:%d:%s", userID, currency)
}

// ListingRef 回傳掛單造成的鎖定與解除鎖定流水所使用的 ref_order_no。
func ListingRef(listingID int64) string {
	return fmt.Sprintf("L%d", listingID)
}

func (r *walletRepository) FreezeInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount string, refOrderNo string) error {
	if err := validateAmount(amount); err != nil {
		return err
	}
	return freezeInTx(ctx, session, userID, currency, amount, refOrderNo)
}

// freezeInTx 在既有交易 session 內把可用餘額轉入凍結餘額，並寫入 type='freeze' 帳本。
// 先以 SELECT ... FOR UPDATE 鎖住錢包列再檢查可用餘額，檢查與扣減之間不會有其他交易插入，
// 因此不需要額外的分散式鎖也不會凍結超過可用餘額。
func freezeInTx(ctx context.Context, session sqlx.Session, userID int64, currency, amount, refOrderNo string) error {
	w, err := lockWalletRow(ctx, session, userID, currency)
	if err != nil {
		return err
	}

	avail, err := decimal.NewFromString(w.AvailableBalance)
	if err != nil {
		return err
	}
	amt, err := decimal.NewFromString(amount)
	if err != nil {
		return apierrors.New(400, "invalid amount")
	}
	if avail.LessThan(amt) {
		return apierrors.New(400, "insufficient balance")
	}

	// 條件式 UPDATE 再守一次：即使上面的檢查被改壞，可用額度不足時也不會異動任何列。
	var newAvail string
	err = session.QueryRowCtx(ctx, &newAvail,
		`UPDATE wallets SET available_balance = available_balance - $2, frozen_balance = frozen_balance + $2, updated_at = NOW()
		 WHERE id = $1 AND available_balance >= $2 RETURNING available_balance::text`,
		w.ID, amount,
	)
	if err == sqlx.ErrNotFound {
		return apierrors.New(400, "insufficient balance")
	}
	if err != nil {
		return err
	}

	_, err = session.ExecCtx(ctx,
		`INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no)
		 VALUES ($1, 'freeze', -$2::numeric, $3, NULLIF($4, ''))`,
		w.ID, amount, newAvail, refOrderNo,
	)
	return err
}

func (r *walletRepository) LockInTx(ctx context.Context, session sqlx.Session, userID int64, currency string) error {
	_, err := lockWalletRow(ctx, session, userID, currency)
	return err
}

func (r *walletRepository) DeductFrozenForWithdrawalInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, receive, fee, networkFee decimal.Decimal, refOrderNo, txHash string) error {
	receiveStr, err := storableAmountString(receive)
	if err != nil {
		return err
	}
	for _, charge := range []decimal.Decimal{fee, networkFee} {
		if charge.IsNegative() || !money.IsStorable(charge) {
			return apierrors.New(400, "invalid amount")
		}
	}
	w, err := lockWalletRow(ctx, session, userID, currency)
	if err != nil {
		return err
	}
	if err := deductFrozenWithLedgerInTx(ctx, session, w.ID, receiveStr, ledgerTypeCryptoWithdraw, refOrderNo, txHash); err != nil {
		return err
	}
	if !fee.IsZero() {
		if err := deductFrozenWithLedgerInTx(ctx, session, w.ID, amountString(fee), ledgerTypeFeeDeduct, refOrderNo, txHash); err != nil {
			return err
		}
	}
	if networkFee.IsZero() {
		return nil
	}
	return deductFrozenWithLedgerInTx(ctx, session, w.ID, amountString(networkFee), ledgerTypeNetworkFeeDeduct, refOrderNo, txHash)
}

func (r *walletRepository) LockIncreaseInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount decimal.Decimal, ledgerType, refOrderNo string) error {
	amountStr, err := storableAmountString(amount)
	if err != nil {
		return err
	}
	if ledgerType == "" {
		return apierrors.New(400, "ledger type required")
	}
	w, err := lockWalletRow(ctx, session, userID, currency)
	if err != nil {
		return err
	}
	var newFrozen string
	if err := session.QueryRowCtx(ctx, &newFrozen,
		`UPDATE wallets SET frozen_balance = frozen_balance + $2, updated_at = NOW()
		 WHERE id = $1 RETURNING frozen_balance::text`,
		w.ID, amountStr,
	); err != nil {
		return err
	}
	_, err = session.ExecCtx(ctx,
		`INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no)
		 VALUES ($1, $2, $3, $4, NULLIF($5, ''))`,
		w.ID, ledgerType, amountStr, newFrozen, refOrderNo,
	)
	return err
}

func (r *walletRepository) LockReleaseInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount decimal.Decimal, ledgerType, refOrderNo string) error {
	amountStr, err := storableAmountString(amount)
	if err != nil {
		return err
	}
	if ledgerType == "" {
		return apierrors.New(400, "ledger type required")
	}
	w, err := lockWalletRow(ctx, session, userID, currency)
	if err != nil {
		return err
	}
	return deductFrozenWithLedgerInTx(ctx, session, w.ID, amountStr, ledgerType, refOrderNo, "")
}

// deductFrozenWithLedgerInTx 以條件式 UPDATE 自已鎖定的錢包列扣除鎖定額度，並寫入帶 ref_order_no 與 tx_hash 的帳本。
// amount 必須為已驗證的正數字串；鎖定額度不足時回傳 400。
func deductFrozenWithLedgerInTx(ctx context.Context, session sqlx.Session, walletID int64, amount, ledgerType, refOrderNo, txHash string) error {
	var newFrozen string
	err := session.QueryRowCtx(ctx, &newFrozen,
		`UPDATE wallets SET frozen_balance = frozen_balance - $2, updated_at = NOW()
		 WHERE id = $1 AND frozen_balance >= $2 RETURNING frozen_balance::text`,
		walletID, amount,
	)
	if err == sqlx.ErrNotFound {
		return errInsufficientFrozen
	}
	if err != nil {
		return err
	}
	_, err = session.ExecCtx(ctx,
		`INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no, tx_hash)
		 VALUES ($1, $2, -$3::numeric, $4, NULLIF($5, ''), NULLIF($6, ''))`,
		walletID, ledgerType, amount, newFrozen, refOrderNo, txHash,
	)
	return err
}

func (r *walletRepository) UnfreezeInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount decimal.Decimal, refOrderNo string) error {
	amountStr, err := storableAmountString(amount)
	if err != nil {
		return err
	}
	return unfreezeBalanceInTx(ctx, session, userID, currency, amountStr, refOrderNo)
}

func (r *walletRepository) TransferInTx(ctx context.Context, session sqlx.Session, sellerID, buyerID int64, currency string, amount decimal.Decimal, orderNo string) error {
	amountStr, err := storableAmountString(amount)
	if err != nil {
		return err
	}
	negAmountStr := "-" + amountStr

	seller, err := lockWalletRow(ctx, session, sellerID, currency)
	if err != nil {
		return err
	}

	// 先扣賣方鎖定額度：條件式 UPDATE 沒有影響任何列代表鎖定額度不足，直接回錯誤，
	// 買方不會被入帳，呼叫端的整筆交易回滾。
	var sellerNewFrozen string
	err = session.QueryRowCtx(ctx, &sellerNewFrozen,
		`UPDATE wallets SET frozen_balance = frozen_balance - $2, updated_at = NOW()
		 WHERE id = $1 AND frozen_balance >= $2 RETURNING frozen_balance::text`,
		seller.ID, amountStr,
	)
	if err == sqlx.ErrNotFound {
		return errInsufficientFrozen
	}
	if err != nil {
		return err
	}

	if _, err := session.ExecCtx(ctx,
		`INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no) VALUES ($1, 'transfer_out', $2, $3, $4)`,
		seller.ID, negAmountStr, sellerNewFrozen, orderNo,
	); err != nil {
		return err
	}

	var buyer walletRow
	if err := session.QueryRowCtx(ctx, &buyer,
		`INSERT INTO wallets (user_id, currency, available_balance, frozen_balance)
		 VALUES ($1, $2, $3, 0)
		 ON CONFLICT (user_id, currency) DO UPDATE
		 SET available_balance = wallets.available_balance + $3, updated_at = NOW()
		 RETURNING id, user_id, currency, available_balance::text, frozen_balance::text, created_at, updated_at`,
		buyerID, currency, amountStr,
	); err != nil {
		return err
	}

	_, err = session.ExecCtx(ctx,
		`INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no) VALUES ($1, 'transfer_in', $2, $3, $4)`,
		buyer.ID, amountStr, buyer.AvailableBalance, orderNo,
	)
	return err
}

// errInsufficientFrozen 鎖定額度不足以解除鎖定或轉出。
var errInsufficientFrozen = apierrors.New(400, "insufficient frozen balance")

// storableAmountString 驗證 decimal 金額為正數且不超過 18 位小數，回傳固定 18 位小數的字串。
// 超過 18 位小數的金額寫入時會被四捨五入，與呼叫端認知的數值不同，因此一律拒絕。
func storableAmountString(amount decimal.Decimal) (string, error) {
	if !money.IsStorable(amount) {
		return "", apierrors.New(400, "invalid amount")
	}
	amountStr := amountString(amount)
	if err := validateAmount(amountStr); err != nil {
		return "", err
	}
	return amountStr, nil
}

// amountPattern 只接受十進位正數金額字串（不接受正負號與科學記號）。
// 負數金額會讓 `frozen_balance >= $amount` 這類條件式檢查形同虛設（任何餘額都成立），
// 因此所有異動餘額的方法都必須先通過這道驗證。
var amountPattern = regexp.MustCompile(`^\d{1,20}(\.\d{1,18})?$`)

// validateAmount 驗證金額字串為大於零的十進位正數。
func validateAmount(amount string) error {
	if !amountPattern.MatchString(amount) || strings.Trim(amount, "0.") == "" {
		return apierrors.New(400, "invalid amount")
	}
	return nil
}

// withWalletLock 取得該使用者該幣別的分散式鎖後執行 fn（未設定 Redis 時直接執行）。
func (r *walletRepository) withWalletLock(ctx context.Context, userID int64, currency string, fn func(ctx context.Context) error) error {
	if r.rdb == nil {
		return fn(ctx)
	}
	unlock, err := r.rdb.AcquireLock(ctx, walletLockKey(userID, currency), walletLockTTL)
	if err != nil {
		return err
	}
	defer unlock()
	return fn(ctx)
}

// lockWalletRow 以 SELECT ... FOR UPDATE 鎖定並讀取錢包列；錢包不存在時回傳 400。
func lockWalletRow(ctx context.Context, session sqlx.Session, userID int64, currency string) (walletRow, error) {
	var w walletRow
	err := session.QueryRowCtx(ctx, &w,
		`SELECT id, user_id, currency, available_balance::text, frozen_balance::text
		 FROM wallets WHERE user_id = $1 AND currency = $2 FOR UPDATE`,
		userID, currency,
	)
	if err == sqlx.ErrNotFound {
		return w, apierrors.New(400, "wallet not found for currency "+currency)
	}
	return w, err
}

func (r *walletRepository) FindByUserID(ctx context.Context, userID int64) ([]*entity.Wallet, error) {
	var rows []*entity.Wallet
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT id, user_id, currency, available_balance::text, frozen_balance::text, created_at, updated_at
		 FROM wallets WHERE user_id = $1 ORDER BY currency ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (r *walletRepository) FindOne(ctx context.Context, userID int64, currency string) (*entity.Wallet, error) {
	var w entity.Wallet
	err := r.db.QueryRowCtx(ctx, &w,
		`SELECT id, user_id, currency, available_balance::text, frozen_balance::text, created_at, updated_at
		 FROM wallets WHERE user_id = $1 AND currency = $2`,
		userID, currency,
	)
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (r *walletRepository) ListLedgers(ctx context.Context, walletID int64, limit, offset int) ([]*entity.WalletLedger, int64, error) {
	return r.ListLedgersFiltered(ctx, walletID, LedgerFilter{}, limit, offset)
}

func (r *walletRepository) ListLedgersFiltered(ctx context.Context, walletID int64, filter LedgerFilter, limit, offset int) ([]*entity.WalletLedger, int64, error) {
	if limit <= 0 {
		limit = defaultLedgerPageSize
	}
	if offset < 0 {
		offset = 0
	}
	where, args, err := walletLedgerWhere(walletID, filter)
	if err != nil {
		return nil, 0, err
	}

	var total int64
	if err := r.db.QueryRowCtx(ctx, &total, `SELECT COUNT(*) FROM wallet_ledgers l WHERE `+where, args...); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []*entity.WalletLedger{}, 0, nil
	}

	var rows []*entity.WalletLedger
	if err := r.db.QueryRowsCtx(ctx, &rows,
		fmt.Sprintf(`SELECT l.id, l.wallet_id, l.type, l.amount::text, l.balance_after::text, l.ref_order_no, l.created_at
		 FROM wallet_ledgers l WHERE %s
		 ORDER BY l.created_at DESC, l.id DESC
		 LIMIT $%d OFFSET $%d`, where, len(args)+1, len(args)+2),
		append(args, limit, offset)...,
	); err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (r *walletRepository) Deposit(ctx context.Context, userID int64, currency string, amount string) (string, string, error) {
	if err := validateAmount(amount); err != nil {
		return "", "", err
	}

	var w walletRow
	err := r.withWalletLock(ctx, userID, currency, func(ctx context.Context) error {
		return r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
			if err := session.QueryRowCtx(ctx, &w,
				`INSERT INTO wallets (user_id, currency, available_balance, frozen_balance)
				 VALUES ($1, $2, $3, 0)
				 ON CONFLICT (user_id, currency) DO UPDATE
				 SET available_balance = wallets.available_balance + $3, updated_at = NOW()
				 RETURNING id, user_id, currency, available_balance::text, frozen_balance::text`,
				userID, currency, amount,
			); err != nil {
				return err
			}

			_, err := session.ExecCtx(ctx,
				`INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after)
				 VALUES ($1, 'deposit', $2, $3)`,
				w.ID, amount, w.AvailableBalance,
			)
			return err
		})
	})
	if err != nil {
		return "", "", err
	}
	return w.AvailableBalance, w.FrozenBalance, nil
}

func (r *walletRepository) DepositWithLedgerType(ctx context.Context, userID int64, currency string, amount string, ledgerType string, refOrderNo string) error {
	if err := validateAmount(amount); err != nil {
		return err
	}

	return r.withWalletLock(ctx, userID, currency, func(ctx context.Context) error {
		return r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
			return depositWithLedgerTypeInTx(ctx, session, userID, currency, amount, ledgerType, refOrderNo, "")
		})
	})
}

func (r *walletRepository) DepositWithLedgerTypeInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount string, ledgerType string, refOrderNo string) error {
	if err := validateAmount(amount); err != nil {
		return err
	}
	return depositWithLedgerTypeInTx(ctx, session, userID, currency, amount, ledgerType, refOrderNo, "")
}

func (r *walletRepository) DepositWithTxHashInTx(ctx context.Context, session sqlx.Session, userID int64, currency, amount, ledgerType, refOrderNo, txHash string) error {
	if err := validateAmount(amount); err != nil {
		return err
	}
	return depositWithLedgerTypeInTx(ctx, session, userID, currency, amount, ledgerType, refOrderNo, txHash)
}

// depositWithLedgerTypeInTx 在既有交易 session 內把金額加到 available_balance（錢包不存在則建立），
// 並寫入指定類型的帳本（txHash 為空字串時帳本的 tx_hash 存為 NULL）。
// 呼叫端必須先通過 validateAmount，避免負數金額寫成扣款。
func depositWithLedgerTypeInTx(ctx context.Context, session sqlx.Session, userID int64, currency, amount, ledgerType, refOrderNo, txHash string) error {
	var w walletRow
	if err := session.QueryRowCtx(ctx, &w,
		`INSERT INTO wallets (user_id, currency, available_balance, frozen_balance)
		 VALUES ($1, $2, $3, 0)
		 ON CONFLICT (user_id, currency) DO UPDATE
		 SET available_balance = wallets.available_balance + $3, updated_at = NOW()
		 RETURNING id, user_id, currency, available_balance::text, frozen_balance::text`,
		userID, currency, amount,
	); err != nil {
		return err
	}

	_, err := session.ExecCtx(ctx,
		`INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no, tx_hash)
		 VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))`,
		w.ID, ledgerType, amount, w.AvailableBalance, refOrderNo, txHash,
	)
	return err
}

func (r *walletRepository) DeductFrozenBalance(ctx context.Context, userID int64, currency string, amount string) error {
	if err := validateAmount(amount); err != nil {
		return err
	}

	return r.withWalletLock(ctx, userID, currency, func(ctx context.Context) error {
		return r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
			return deductFrozenBalanceInTx(ctx, session, userID, currency, amount, defaultWithdrawLedgerType)
		})
	})
}

func (r *walletRepository) DeductFrozenBalanceWithLedgerTypeInTx(ctx context.Context, session sqlx.Session, userID int64, currency, amount, ledgerType string) error {
	if err := validateAmount(amount); err != nil {
		return err
	}
	return deductFrozenBalanceInTx(ctx, session, userID, currency, amount, ledgerType)
}

// deductFrozenBalanceInTx 在既有交易 session 內自 frozen_balance 永久扣除金額並寫入指定類型的帳本。
// 呼叫端必須先通過 validateAmount，避免負數金額讓 `frozen_balance >= $2` 的條件形同虛設。
func deductFrozenBalanceInTx(ctx context.Context, session sqlx.Session, userID int64, currency, amount, ledgerType string) error {
	w, err := lockWalletRow(ctx, session, userID, currency)
	if err != nil {
		return err
	}

	// 條件式 UPDATE：凍結餘額不足時不會異動任何列，靠 RowsAffected 攔截，
	// 不可只靠先前 SELECT 的值判斷（legacy 版本沒有這道檢查，會扣成負數）。
	res, err := session.ExecCtx(ctx,
		`UPDATE wallets SET frozen_balance = frozen_balance - $2, updated_at = NOW()
		 WHERE id = $1 AND frozen_balance >= $2`,
		w.ID, amount,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return apierrors.New(400, "insufficient frozen balance")
	}

	var newFrozen string
	if err := session.QueryRowCtx(ctx, &newFrozen,
		`SELECT frozen_balance::text FROM wallets WHERE id = $1`,
		w.ID,
	); err != nil {
		return err
	}

	// balance_after 記錄異動後的凍結餘額（與既有 transfer_out 帳本一致：
	// 提領扣的是凍結餘額，available_balance 並未變動）。
	_, err = session.ExecCtx(ctx,
		`INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after)
		 VALUES ($1, $2, $3, $4)`,
		w.ID, ledgerType, "-"+amount, newFrozen,
	)
	return err
}

func (r *walletRepository) UnfreezeBalance(ctx context.Context, userID int64, currency string, amount string) error {
	if err := validateAmount(amount); err != nil {
		return err
	}

	return r.withWalletLock(ctx, userID, currency, func(ctx context.Context) error {
		return r.db.TransactCtx(ctx, func(ctx context.Context, session sqlx.Session) error {
			return unfreezeBalanceInTx(ctx, session, userID, currency, amount, "")
		})
	})
}

func (r *walletRepository) UnfreezeBalanceInTx(ctx context.Context, session sqlx.Session, userID int64, currency, amount string) error {
	if err := validateAmount(amount); err != nil {
		return err
	}
	return unfreezeBalanceInTx(ctx, session, userID, currency, amount, "")
}

// unfreezeBalanceInTx 在既有交易 session 內把凍結餘額退回可用餘額，並寫入 type='unfreeze' 帳本
// （refOrderNo 為空字串時 ref_order_no 存為 NULL）。
// 呼叫端必須先通過 validateAmount，避免負數金額讓 `frozen_balance >= $2` 的條件形同虛設。
func unfreezeBalanceInTx(ctx context.Context, session sqlx.Session, userID int64, currency, amount, refOrderNo string) error {
	w, err := lockWalletRow(ctx, session, userID, currency)
	if err != nil {
		return err
	}

	// 條件式 UPDATE + RowsAffected：凍結餘額不足視為衝突，回傳 400 而非靜默通過。
	res, err := session.ExecCtx(ctx,
		`UPDATE wallets SET frozen_balance = frozen_balance - $2, available_balance = available_balance + $2, updated_at = NOW()
		 WHERE id = $1 AND frozen_balance >= $2`,
		w.ID, amount,
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errInsufficientFrozen
	}

	var newAvail string
	if err := session.QueryRowCtx(ctx, &newAvail,
		`SELECT available_balance::text FROM wallets WHERE id = $1`,
		w.ID,
	); err != nil {
		return err
	}

	_, err = session.ExecCtx(ctx,
		`INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no)
		 VALUES ($1, 'unfreeze', $2, $3, NULLIF($4, ''))`,
		w.ID, amount, newAvail, refOrderNo,
	)
	return err
}

func (r *walletRepository) ForceUnfreezeInTx(ctx context.Context, session sqlx.Session, userID int64, currency string, amount decimal.Decimal, refOrderNo string) error {
	w, err := lockWalletRow(ctx, session, userID, currency)
	if err != nil {
		return err
	}
	frozen, err := decimal.NewFromString(w.FrozenBalance)
	if err != nil {
		return apierrors.ErrInternal
	}
	actual := decimal.Min(amount, frozen)
	if !actual.IsPositive() {
		return nil
	}
	actualStr, err := storableAmountString(actual)
	if err != nil {
		return err
	}
	res, err := session.ExecCtx(ctx,
		`UPDATE wallets SET frozen_balance = frozen_balance - $2, available_balance = available_balance + $2, updated_at = NOW()
		 WHERE id = $1`,
		w.ID, actualStr,
	)
	if err != nil {
		return err
	}
	if _, err = res.RowsAffected(); err != nil {
		return err
	}
	var newAvail string
	if err := session.QueryRowCtx(ctx, &newAvail,
		`SELECT available_balance::text FROM wallets WHERE id = $1`,
		w.ID,
	); err != nil {
		return err
	}
	_, err = session.ExecCtx(ctx,
		`INSERT INTO wallet_ledgers (wallet_id, type, amount, balance_after, ref_order_no)
		 VALUES ($1, 'unfreeze', $2, $3, NULLIF($4, ''))`,
		w.ID, actualStr, newAvail, refOrderNo,
	)
	return err
}

func (r *walletRepository) SumCurrencyBalance(ctx context.Context, currency string) (string, error) {
	var total string
	err := r.db.QueryRowCtx(ctx, &total,
		`SELECT COALESCE(SUM(available_balance + frozen_balance), 0)::text FROM wallets WHERE currency = $1`,
		currency,
	)
	return total, err
}

func (r *walletRepository) CreateEmpty(ctx context.Context, userID int64, currency string) error {
	_, err := r.db.ExecCtx(ctx,
		`INSERT INTO wallets (user_id, currency, available_balance, frozen_balance)
		 VALUES ($1, $2, 0, 0)`,
		userID, currency,
	)
	return err
}

func (r *walletRepository) CreateEmptyInTx(ctx context.Context, session sqlx.Session, userID int64, currency string) error {
	_, err := session.ExecCtx(ctx,
		`INSERT INTO wallets (user_id, currency, available_balance, frozen_balance)
		 VALUES ($1, $2, 0, 0)
		 ON CONFLICT (user_id, currency) DO NOTHING`,
		userID, currency,
	)
	return err
}

func (r *walletRepository) AcquireLocks(ctx context.Context, userIDs []int64, currency string) (unlock func(), err error) {
	if r.rdb == nil {
		return func() {}, nil
	}
	keys := make([]string, len(userIDs))
	for i, uid := range userIDs {
		keys[i] = walletLockKey(uid, currency)
	}
	return r.rdb.AcquireLocks(ctx, keys, walletLockTTL)
}

// amountString 把金額格式化為固定 18 位小數的字串，凍結、釋放與轉帳使用同一種格式才會是同一個數值。
func amountString(amount decimal.Decimal) string {
	return amount.StringFixed(money.Scale)
}
