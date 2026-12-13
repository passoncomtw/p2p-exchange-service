package walletrepo

import (
	"context"
	"fmt"
	"strings"
)

type orderMerchantNameRow struct {
	OrderNo string `db:"order_no"`
	Name    string `db:"name"`
}

// orderOwnerMerchantNamesQuery 掛單擁有者：sell 掛單為賣方、buy 掛單為買方（同 entity.Order.OwnerID）；%s 為參數佔位符清單。
const orderOwnerMerchantNamesQuery = `SELECT o.order_no, m.name FROM orders o
	JOIN merchants m ON m.app_user_id = CASE o.listing_type WHEN 'sell' THEN o.seller_id WHEN 'buy' THEN o.buyer_id END
	WHERE o.order_no IN (%s)`

func (r *walletRepository) OrderOwnerMerchantNames(ctx context.Context, orderNos []string) (map[string]string, error) {
	names := make(map[string]string, len(orderNos))
	if len(orderNos) == 0 {
		return names, nil
	}
	placeholders := make([]string, len(orderNos))
	args := make([]any, len(orderNos))
	for i, orderNo := range orderNos {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = orderNo
	}
	var rows []orderMerchantNameRow
	if err := r.db.QueryRowsCtx(ctx, &rows, fmt.Sprintf(orderOwnerMerchantNamesQuery, strings.Join(placeholders, ", ")), args...); err != nil {
		return nil, err
	}
	for _, row := range rows {
		names[row.OrderNo] = row.Name
	}
	return names, nil
}
