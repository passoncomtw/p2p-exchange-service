package walletrepo

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/model/entity"
)

// 商家流水的分類；一筆流水只屬於一個分類，沒有對應分類的類型只在不篩選時出現。
const (
	LedgerCategoryDeposit  = "deposit"  // 充值：鏈上充值、信用卡充值（建立鎖定、入帳、移除鎖定）、手動入金
	LedgerCategoryLock     = "lock"     // 掛單與訂單的鎖定與解除（不含提幣的鎖定）
	LedgerCategoryRelease  = "release"  // 放行轉出
	LedgerCategoryReceive  = "receive"  // 放行入帳（買幣掛單的訂單完成時轉入）
	LedgerCategoryWithdraw = "withdraw" // 提幣：提幣的鎖定與解除、出金、手續費、網路費
)

// LedgerCategories 依顯示順序列出商家流水可用的分類。
var LedgerCategories = []string{LedgerCategoryDeposit, LedgerCategoryLock, LedgerCategoryRelease, LedgerCategoryReceive, LedgerCategoryWithdraw}

// ErrUnknownLedgerCategory 流水分類不在 LedgerCategories 內。
var ErrUnknownLedgerCategory = errors.New("unknown ledger category")

// withdrawalRefPrefix 提幣訂單編號的前綴；提幣的 freeze / unfreeze 以此與掛單、訂單的鎖定區分。
const withdrawalRefPrefix = "CW"

// ledgerCategoryConditions 分類條件只取自此表，不拼接呼叫端的輸入。
var ledgerCategoryConditions = map[string]string{
	LedgerCategoryDeposit: `l.type IN ('deposit', 'crypto_deposit', 'fiat_deposit', 'fiat_dep_lock', 'fiat_dep_credit', 'fiat_dep_release')`,
	LedgerCategoryLock:    `(l.type IN ('freeze', 'unfreeze') AND COALESCE(l.ref_order_no, '') NOT LIKE '` + withdrawalRefPrefix + `%')`,
	LedgerCategoryRelease: `l.type = 'transfer_out'`,
	LedgerCategoryReceive: `l.type = 'transfer_in'`,
	LedgerCategoryWithdraw: `(l.type IN ('withdraw', 'crypto_withdraw', 'fiat_withdraw', 'fee_deduct', 'network_fee_deduct')
		OR (l.type IN ('freeze', 'unfreeze') AND COALESCE(l.ref_order_no, '') LIKE '` + withdrawalRefPrefix + `%'))`,
}

// LedgerFilter 單一錢包流水的篩選；空字串為不篩選。
type LedgerFilter struct {
	Category  string // LedgerCategories 之一
	RefPrefix string // 關聯單號前綴（含完整單號）
}

// AdminLedgerFilter 營運帳務流水的篩選；空字串為不篩選。
type AdminLedgerFilter struct {
	Type      string // wallet_ledgers.type 的精確值
	RefPrefix string // 關聯單號前綴（含完整單號）
}

// likePrefix 把前綴轉成 LIKE 樣式：先跳脫 \ % _，再加上結尾的 %。
func likePrefix(prefix string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix)
	return escaped + "%"
}

// walletLedgerWhere 組出單一錢包流水的 WHERE（資料表別名 l）；篩選值一律走參數。
func walletLedgerWhere(walletID int64, filter LedgerFilter) (string, []interface{}, error) {
	where := "l.wallet_id = $1"
	args := []interface{}{walletID}
	if filter.Category != "" {
		cond, ok := ledgerCategoryConditions[filter.Category]
		if !ok {
			return "", nil, ErrUnknownLedgerCategory
		}
		where += " AND " + cond
	}
	if filter.RefPrefix != "" {
		args = append(args, likePrefix(filter.RefPrefix))
		where += fmt.Sprintf(` AND l.ref_order_no LIKE $%d ESCAPE '\'`, len(args))
	}
	return where, args, nil
}

// adminLedgerWhere 組出營運帳務流水的 WHERE（資料表別名 l）；沒有任何篩選時為 TRUE。
func adminLedgerWhere(filter AdminLedgerFilter) (string, []interface{}) {
	where := "TRUE"
	var args []interface{}
	if filter.Type != "" {
		args = append(args, filter.Type)
		where += fmt.Sprintf(" AND l.type = $%d", len(args))
	}
	if filter.RefPrefix != "" {
		args = append(args, likePrefix(filter.RefPrefix))
		where += fmt.Sprintf(` AND l.ref_order_no LIKE $%d ESCAPE '\'`, len(args))
	}
	return where, args
}

func (r *walletRepository) ListLedgersForAdmin(ctx context.Context, filter AdminLedgerFilter, limit, offset int64) ([]*entity.WalletLedgerAdminRow, error) {
	where, args := adminLedgerWhere(filter)
	var rows []*entity.WalletLedgerAdminRow
	err := r.db.QueryRowsCtx(ctx, &rows,
		fmt.Sprintf(`SELECT l.id, w.user_id, COALESCE(m.name, u.username) AS owner_name,
		        CASE WHEN m.name IS NULL THEN u.phone END AS owner_phone, w.currency, l.type,
		        l.amount::text AS amount, l.balance_after::text AS balance_after, l.ref_order_no, l.created_at
		 FROM wallet_ledgers l
		 JOIN wallets w ON w.id = l.wallet_id
		 JOIN app_users u ON u.id = w.user_id
		 LEFT JOIN merchants m ON m.app_user_id = u.id
		 WHERE %s
		 ORDER BY l.created_at DESC, l.id DESC
		 LIMIT $%d OFFSET $%d`, where, len(args)+1, len(args)+2),
		append(args, limit, offset)...,
	)
	return rows, err
}

func (r *walletRepository) CountLedgersForAdmin(ctx context.Context, filter AdminLedgerFilter) (int64, error) {
	where, args := adminLedgerWhere(filter)
	var total int64
	err := r.db.QueryRowCtx(ctx, &total, `SELECT COUNT(*) FROM wallet_ledgers l WHERE `+where, args...)
	return total, err
}

func (r *walletRepository) CountLedgersByTypeForAdmin(ctx context.Context, refPrefix string) (map[string]int64, error) {
	// 各類型筆數只受關聯單號搜尋影響，不受類型篩選影響：切換類型時其他類型的筆數維持可見。
	where, args := adminLedgerWhere(AdminLedgerFilter{RefPrefix: refPrefix})
	var rows []struct {
		Type  string `db:"type"`
		Count int64  `db:"count"`
	}
	err := r.db.QueryRowsCtx(ctx, &rows,
		`SELECT l.type, COUNT(*) AS count FROM wallet_ledgers l WHERE `+where+` GROUP BY l.type`, args...)
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int64, len(rows))
	for _, row := range rows {
		counts[row.Type] = row.Count
	}
	return counts, nil
}
