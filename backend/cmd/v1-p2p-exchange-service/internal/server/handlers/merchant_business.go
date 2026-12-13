package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest/httpx"
	app_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/app"
	merchant_interface "p2p-exchange/cmd/v1-p2p-exchange-service/internal/interfaces/merchant"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/middleware"
	cryptodeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_deposit"
	cryptowithdraw_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/crypto_withdraw"
	listing_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/listing"
	merchant_order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_order"
	merchant_trade_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/merchant_trade"
	order_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order"
	payment_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/payment_method"
	wallet_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/wallet"
	apierrors "p2p-exchange/internal/errors"
	"p2p-exchange/internal/response"
)

// merchantWalletCurrency 商家錢包唯一開放的幣別。
const merchantWalletCurrency = "USDT"

const messageBadRequest = "請求格式錯誤"

// MerchantBusinessHandler 商家業務（錢包、充值與下發、收款方式、掛單、訂單）。
// 薄層：呼叫既有的 App 服務，使用者身分一律為商家授權中介層放入的商家專屬 app_users.id，
// 不讀取 context 的 uid，也不接受呼叫端指定。只開放正常（active）商家。
type MerchantBusinessHandler struct {
	walletSvc        wallet_service.WalletService
	depositSvc       cryptodeposit_service.CryptoDepositService
	withdrawSvc      cryptowithdraw_service.CryptoWithdrawService
	paymentSvc       payment_service.PaymentMethodService
	listingSvc       listing_service.ListingService
	orderSvc         order_service.OrderService
	tradeSvc         merchant_trade_service.MerchantTradeService
	merchantOrderSvc merchant_order_service.MerchantOrderService
}

func NewMerchantBusinessHandler(
	walletSvc wallet_service.WalletService,
	depositSvc cryptodeposit_service.CryptoDepositService,
	withdrawSvc cryptowithdraw_service.CryptoWithdrawService,
	paymentSvc payment_service.PaymentMethodService,
	listingSvc listing_service.ListingService,
	orderSvc order_service.OrderService,
	tradeSvc merchant_trade_service.MerchantTradeService,
	merchantOrderSvc merchant_order_service.MerchantOrderService,
) *MerchantBusinessHandler {
	return &MerchantBusinessHandler{
		walletSvc:        walletSvc,
		depositSvc:       depositSvc,
		withdrawSvc:      withdrawSvc,
		paymentSvc:       paymentSvc,
		listingSvc:       listingSvc,
		orderSvc:         orderSvc,
		tradeSvc:         tradeSvc,
		merchantOrderSvc: merchantOrderSvc,
	}
}

// ListWallets 商家錢包餘額。
//
//	@Summary		商家錢包餘額
//	@Description	回傳各幣別的可用與鎖定額度（商家開通時已建立 USDT 錢包）。
//	@Tags			merchant-wallets
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=app_interface.ListWalletsResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/wallets [get]
func (h *MerchantBusinessHandler) ListWallets(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	resp, err := h.walletSvc.ListWallets(r.Context(), current.AppUserID)
	writeMerchantResult(w, r, resp, err)
}

// ListLedgers 商家 USDT 帳本流水。
//
//	@Summary		商家 USDT 帳本流水
//	@Description	依時間新到舊分頁（limit 預設 20、上限 100），回傳 total。
//	@Description	category 篩選分類：deposit 充值（含信用卡充值）、lock 掛單與訂單的鎖定與解除、release 放行轉出、receive 放行入帳、withdraw 提幣（含提幣的鎖定與解除、手續費、網路費）；
//	@Description	ref 為關聯單號前綴搜尋（輸入完整單號即精確），至多 30 字元。
//	@Tags			merchant-wallets
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	merchant_interface.ListLedgersRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=app_interface.ListWalletLedgersResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		404	{object}	response.ErrorBody	"錢包不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/wallets/USDT/ledgers [get]
func (h *MerchantBusinessHandler) ListLedgers(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.ListLedgersRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	resp, err := h.walletSvc.ListLedgersFiltered(r.Context(), current.AppUserID, merchantWalletCurrency, req.Category, req.Ref, req.Limit, req.Offset)
	writeMerchantResult(w, r, resp, err)
}

// GetDepositInfo 商家 USDT 充值資訊。
//
//	@Summary		商家 USDT 充值資訊
//	@Description	專屬地址功能啟用時回傳商家帳號的專屬充值地址（memo 為空字串、memoRequired 為 false）；
//	@Description	未啟用時回傳平台收款地址與商家專屬 memo（memoRequired 為 true，轉帳時必須帶入 memo 才能自動入帳）。
//	@Tags			merchant-wallets
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=app_interface.GetCryptoDepositInfoResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		503	{object}	response.ErrorBody	"商家功能或 USDT 充值功能暫不開放"
//	@Router			/merchant/wallets/crypto/deposit-info [get]
func (h *MerchantBusinessHandler) GetDepositInfo(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	resp, err := h.depositSvc.GetDepositInfo(r.Context(), current.AppUserID)
	writeMerchantResult(w, r, resp, err)
}

// ListDeposits 商家 USDT 充值紀錄。
//
//	@Summary		商家 USDT 充值紀錄
//	@Tags			merchant-wallets
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	merchant_interface.PageRequest	false	"分頁（limit 上限 100）"
//	@Success		200	{object}	response.Body{data=app_interface.AppListCryptoDepositsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/wallets/crypto/deposits [get]
func (h *MerchantBusinessHandler) ListDeposits(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.PageRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	resp, err := h.depositSvc.ListDeposits(r.Context(), current.AppUserID, req.Limit, req.Offset)
	writeMerchantResult(w, r, resp, err)
}

// ListWithdrawals 商家 USDT 下發（提領）紀錄。
//
//	@Summary		商家 USDT 下發紀錄
//	@Tags			merchant-wallets
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	merchant_interface.PageRequest	false	"分頁（limit 上限 100）"
//	@Success		200	{object}	response.Body{data=app_interface.AppListCryptoWithdrawalsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/wallets/crypto/withdrawals [get]
func (h *MerchantBusinessHandler) ListWithdrawals(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.PageRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	resp, err := h.withdrawSvc.ListWithdrawals(r.Context(), current.AppUserID, req.Limit, req.Offset)
	writeMerchantResult(w, r, resp, err)
}

// GetWithdrawInfo 商家 USDT 下發費用資訊。
//
//	@Summary		商家 USDT 下發費用資訊
//	@Description	回傳目前的平台手續費、鏈上網路費與單筆最低數量；預估到帳 = 輸入數量 - 手續費 - 網路費。
//	@Description	送出時以 expectedFee、expectedNetworkFee 帶入此處的費用，已變更時回 409。
//	@Tags			merchant-wallets
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=app_interface.CryptoWithdrawInfoResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/wallets/crypto/withdraw-info [get]
func (h *MerchantBusinessHandler) GetWithdrawInfo(w http.ResponseWriter, r *http.Request) {
	if _, ok := requireMerchant(w, r); !ok {
		return
	}
	resp, err := h.withdrawSvc.GetWithdrawInfo(r.Context())
	writeMerchantResult(w, r, resp, err)
}

// Withdraw 商家 USDT 下發（提領）申請。
//
//	@Summary		商家 USDT 下發申請
//	@Description	須附二次驗證碼（totpCode）。驗證通過後凍結對應餘額並建立申請，最低 10 USDT；鏈上送出 amount - 手續費 - 網路費。
//	@Description	expectedNetworkFee 必填，未帶、空白或無效回 400，與目前網路費不同時回 409（expectedFee 選填，不同時回 409）。
//	@Description	未帶驗證碼、驗證碼錯誤或已使用過皆回 400，不建立申請也不凍結；與登入共用失敗計數，連續 5 次鎖定 15 分鐘（429）。
//	@Tags			merchant-wallets
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	merchant_interface.CryptoWithdrawRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=app_interface.CryptoWithdrawalItem}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤、驗證碼缺漏或錯誤、地址或金額不合法、餘額不足"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		429	{object}	response.ErrorBody	"失敗次數過多"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/wallets/crypto/withdraw [post]
func (h *MerchantBusinessHandler) Withdraw(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.CryptoWithdrawRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	resp, err := h.tradeSvc.RequestWithdraw(r.Context(), tradeMerchant(current), req)
	writeMerchantResult(w, r, resp, err)
}

// ListPaymentMethods 商家收款方式。
//
//	@Summary		商家收款方式
//	@Description	只回傳啟用中的收款方式。
//	@Tags			merchant-payment-methods
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=app_interface.ListPaymentMethodsResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/payment-methods [get]
func (h *MerchantBusinessHandler) ListPaymentMethods(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	resp, err := h.paymentSvc.List(r.Context(), current.AppUserID)
	writeMerchantResult(w, r, resp, err)
}

// CreatePaymentMethod 新增商家收款方式。
//
//	@Summary		新增商家收款方式
//	@Description	欄位與 App 的新增收款帳戶相同；type 目前僅支援 bank_transfer。
//	@Description	商家只能有一個啟用中的收款方式（即掛單的收款帳戶），已有時回 409。
//	@Tags			merchant-payment-methods
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	app_interface.CreatePaymentMethodRequest	true	"請求內容"
//	@Success		200	{object}	response.Body{data=app_interface.CreatePaymentMethodResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		409	{object}	response.ErrorBody	"已有收款方式"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/payment-methods [post]
func (h *MerchantBusinessHandler) CreatePaymentMethod(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req app_interface.CreatePaymentMethodRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	resp, err := h.tradeSvc.CreatePaymentMethod(r.Context(), tradeMerchant(current), req)
	writeMerchantResult(w, r, resp, err)
}

// ChangePaymentMethod 更換商家收款帳戶。
//
//	@Summary		更換商家收款帳戶
//	@Description	須附二次驗證碼（totpCode），與提幣相同：未帶、錯誤或已使用過皆回 400 且不異動；與登入共用失敗計數，連續 5 次鎖定 15 分鐘（429）。
//	@Description	驗證通過後在同一交易內停用本人全部啟用中的收款方式、新增新帳戶（type 固定 bank_transfer），並把上架中與暫停中的掛單改用新帳戶；
//	@Description	既有訂單不改寫，仍使用原帳戶。路徑 id 須為本人啟用中的收款方式，否則 404 且不異動（驗證碼已使用）。
//	@Description	bankName、accountName、accountNumber 去除前後空白後必填，長度上限 100 / 100 / 50 字，帳號只允許數字與連字號。
//	@Description	回應含新帳戶 id 與本人為賣方的進行中訂單（matched、paid、releasing）筆數。
//	@Tags			merchant-payment-methods
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path	int												true	"目前啟用中的收款方式 ID"	Example(1)
//	@Param			request	body	merchant_interface.ChangePaymentMethodRequest	true	"新的收款帳戶與二次驗證碼"
//	@Success		200	{object}	response.Body{data=merchant_interface.ChangePaymentMethodResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤、欄位不合法、驗證碼缺漏或錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		404	{object}	response.ErrorBody	"收款方式不存在、不是本人的或已停用"
//	@Failure		429	{object}	response.ErrorBody	"失敗次數過多"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/payment-methods/{id} [put]
func (h *MerchantBusinessHandler) ChangePaymentMethod(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.ChangePaymentMethodRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	resp, err := h.tradeSvc.ChangePaymentMethod(r.Context(), tradeMerchant(current), req)
	writeMerchantResult(w, r, resp, err)
}

// ListListings 商家本人的掛單。
//
//	@Summary		商家本人的掛單
//	@Description	只回傳本人的掛單，依建立時間新到舊。
//	@Tags			merchant-listings
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	merchant_interface.ListListingsRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=app_interface.ListListingsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/listings [get]
func (h *MerchantBusinessHandler) ListListings(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.ListListingsRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	resp, err := h.listingSvc.ListMine(r.Context(), current.AppUserID, app_interface.ListListingsRequest{
		Status: req.Status, Limit: req.Limit, Offset: req.Offset,
	})
	writeMerchantResult(w, r, resp, err)
}

// CreateListing 商家建立賣幣或買幣掛單。
//
//	@Summary		商家建立掛單
//	@Description	type 省略或為 sell 為賣幣掛單、buy 為買幣掛單，其他值 400。
//	@Description	賣幣掛單建立時鎖定 totalAmount 的 USDT（可用額度不足 400），收款帳戶固定為本人唯一啟用中的收款方式（沒有時 400）。
//	@Description	買幣掛單建立時不鎖定額度、不需要收款方式；使用者下單時鎖定自己的 USDT。訂單付款時限取自系統設定，掛單不可設定。
//	@Description	minOrderFiat 不可低於系統單筆下限、maxOrderFiat 不可高於系統單筆上限；price 最多 8 位小數。商家在建立當下已停權時回 401。
//	@Tags			merchant-listings
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			request	body	merchant_interface.CreateListingRequest	true	"掛單內容"
//	@Success		200	{object}	response.Body{data=app_interface.CreateListingResponse}
//	@Failure		400	{object}	response.ErrorBody	"參數驗證失敗、尚無收款方式或可用額度不足"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		409	{object}	response.ErrorBody	"收款方式不只一筆"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/listings [post]
func (h *MerchantBusinessHandler) CreateListing(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.CreateListingRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	resp, err := h.tradeSvc.CreateListing(r.Context(), tradeMerchant(current), req)
	writeMerchantResult(w, r, resp, err)
}

// UpdateListing 商家修改掛單。
//
//	@Summary		商家修改掛單
//	@Description	僅本人上架中或暫停中的掛單；可改單價與單筆限額（驗證同建立），只套用到之後成立的訂單，進行中訂單不受影響。
//	@Tags			merchant-listings
//	@Security		ApiKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path	int										true	"掛單 ID"	Example(1)
//	@Param			request	body	merchant_interface.UpdateListingRequest	true	"新的單價與單筆限額"
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤、參數驗證失敗或狀態不可修改"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302），或不是本人的掛單"
//	@Failure		404	{object}	response.ErrorBody	"掛單不存在"
//	@Failure		409	{object}	response.ErrorBody	"掛單狀態已變更"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/listings/{id} [put]
func (h *MerchantBusinessHandler) UpdateListing(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.UpdateListingRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	err := h.tradeSvc.UpdateListing(r.Context(), tradeMerchant(current), req)
	writeMerchantResult(w, r, nil, err)
}

// PauseListing 商家暫停掛單。
//
//	@Summary		商家暫停掛單
//	@Description	僅本人上架中的掛單；暫停後不出現在市場、不可被下單，鎖定額度不變。
//	@Tags			merchant-listings
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"掛單 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或掛單不是上架中"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302），或不是本人的掛單"
//	@Failure		404	{object}	response.ErrorBody	"掛單不存在"
//	@Failure		409	{object}	response.ErrorBody	"掛單狀態已變更"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/listings/{id}/pause [put]
func (h *MerchantBusinessHandler) PauseListing(w http.ResponseWriter, r *http.Request) {
	h.listingAction(w, r, h.tradeSvc.PauseListing)
}

// ResumeListing 商家恢復掛單。
//
//	@Summary		商家恢復掛單
//	@Description	僅本人暫停中的掛單；恢復為上架中。
//	@Tags			merchant-listings
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"掛單 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或掛單不是暫停中"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302），或不是本人的掛單"
//	@Failure		404	{object}	response.ErrorBody	"掛單不存在"
//	@Failure		409	{object}	response.ErrorBody	"掛單狀態已變更"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/listings/{id}/resume [put]
func (h *MerchantBusinessHandler) ResumeListing(w http.ResponseWriter, r *http.Request) {
	h.listingAction(w, r, h.tradeSvc.ResumeListing)
}

// CancelListing 商家下架掛單。
//
//	@Summary		商家下架掛單
//	@Description	僅本人上架中或暫停中的掛單；剩餘可購數量的鎖定立即轉回可用，
//	@Description	進行中訂單保留的數量待訂單結束（取消或逾時解除鎖定、放行轉給買方）。
//	@Tags			merchant-listings
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"掛單 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或掛單已結束"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302），或不是本人的掛單"
//	@Failure		404	{object}	response.ErrorBody	"掛單不存在"
//	@Failure		409	{object}	response.ErrorBody	"掛單狀態已變更"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/listings/{id}/cancel [put]
func (h *MerchantBusinessHandler) CancelListing(w http.ResponseWriter, r *http.Request) {
	h.listingAction(w, r, h.tradeSvc.CancelListing)
}

// listingAction 只帶路徑 id 的掛單操作（暫停、恢復、下架）。
func (h *MerchantBusinessHandler) listingAction(w http.ResponseWriter, r *http.Request, action func(context.Context, merchant_trade_service.Merchant, int64) error) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.IDPathRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	err := action(r.Context(), tradeMerchant(current), req.ID)
	writeMerchantResult(w, r, nil, err)
}

// ListOrders 商家本人掛單的訂單。
//
//	@Summary		商家訂單
//	@Description	只回傳本人為掛單擁有者的訂單（賣幣掛單本人為賣方、買幣掛單本人為買方），依建立時間新到舊。每筆附放行期限、是否放行逾時與最近一次營運催辦時間。
//	@Tags			merchant-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			request	query	merchant_interface.ListOrdersRequest	false	"查詢條件"
//	@Success		200	{object}	response.Body{data=merchant_interface.ListOrdersResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/orders [get]
func (h *MerchantBusinessHandler) ListOrders(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.ListOrdersRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	resp, err := h.merchantOrderSvc.List(r.Context(), current.AppUserID, req.Status, req.Limit, req.Offset)
	writeMerchantResult(w, r, resp, err)
}

// GetOrderSummary 商家本人掛單的訂單彙總。
//
//	@Summary		商家訂單彙總
//	@Description	本人為掛單擁有者的全部訂單（含買幣掛單）：各狀態筆數，以及各掛單已完成的放行數量與進行中保留的數量。
//	@Tags			merchant-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Success		200	{object}	response.Body{data=merchant_interface.OrderSummaryResponse}
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/orders/summary [get]
func (h *MerchantBusinessHandler) GetOrderSummary(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	resp, err := h.merchantOrderSvc.Summary(r.Context(), current.AppUserID)
	writeMerchantResult(w, r, resp, err)
}

// GetOrder 商家本人掛單的訂單詳情。
//
//	@Summary		商家訂單詳情
//	@Description	只回本人為掛單擁有者的訂單；不是本人的訂單與不存在的訂單回相同的 404。
//	@Description	訂單欄位另含最近一次營運催辦時間（remindedAt）、付款方式（paymentMethod）與綠界交易編號（gatewayTradeNo），
//	@Description	manual 訂單另含收款帳戶（receivingAccount：訂單成立時的帳戶，更換收款帳戶後仍為原帳戶），其餘為 null。
//	@Description	不含虛擬帳號、銀行代碼與付款連結。
//	@Tags			merchant-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body{data=merchant_interface.OrderDetailResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/orders/{id} [get]
func (h *MerchantBusinessHandler) GetOrder(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.IDPathRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	resp, err := h.merchantOrderSvc.Get(r.Context(), current.AppUserID, req.ID)
	writeMerchantResult(w, r, resp, err)
}

// ListOrderLogs 商家本人掛單的訂單處理紀錄。
//
//	@Summary		商家訂單處理紀錄
//	@Description	訂單的狀態轉換紀錄，依時間舊到新；不是本人的訂單與不存在的訂單回相同的 404。
//	@Tags			merchant-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body{data=merchant_interface.OrderLogsResponse}
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302）"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/orders/{id}/logs [get]
func (h *MerchantBusinessHandler) ListOrderLogs(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.IDPathRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	resp, err := h.merchantOrderSvc.ListLogs(r.Context(), current.AppUserID, req.ID)
	writeMerchantResult(w, r, resp, err)
}

// ConfirmOrder 商家確認收款並放行。
//
//	@Summary		商家確認收款並放行
//	@Description	僅本人為掛單擁有者（sell 掛單為賣方、buy 掛單為買方）且為待放行（建立時已有放行期限的 matched，
//	@Description	或 sell 掛單的 paid 舊資料）的訂單；成功後轉為 completed，依實付金額換算的數量（沒有實付金額時為訂單數量）由賣方鎖定放行給買方，
//	@Description	未放行的數量退回掛單（掛單已下架或完成時解除鎖定）。放行不可撤回；同一訂單只會放行一次。
//	@Tags			merchant-orders
//	@Security		ApiKeyAuth
//	@Produce		json
//	@Param			id	path	int	true	"訂單 ID"	Example(1)
//	@Success		200	{object}	response.Body
//	@Failure		400	{object}	response.ErrorBody	"請求格式錯誤或訂單不是待放行"
//	@Failure		401	{object}	response.ErrorBody	"未登入或登入已失效（含停權）"
//	@Failure		403	{object}	response.ErrorBody	"尚未完成首次設定（code 40302），或本人不是掛單擁有者"
//	@Failure		404	{object}	response.ErrorBody	"訂單不存在"
//	@Failure		409	{object}	response.ErrorBody	"訂單狀態已變更，或沒有可放行的數量"
//	@Failure		500	{object}	response.ErrorBody	"內部錯誤"
//	@Failure		503	{object}	response.ErrorBody	"商家功能暫不開放"
//	@Router			/merchant/orders/{id}/confirm [put]
func (h *MerchantBusinessHandler) ConfirmOrder(w http.ResponseWriter, r *http.Request) {
	current, ok := requireMerchant(w, r)
	if !ok {
		return
	}
	var req merchant_interface.IDPathRequest
	if !parseMerchantRequest(w, r, &req) {
		return
	}
	err := h.orderSvc.Confirm(r.Context(), current.AppUserID, req.ID)
	writeMerchantResult(w, r, nil, err)
}

func tradeMerchant(current middleware.CurrentMerchant) merchant_trade_service.Merchant {
	return merchant_trade_service.Merchant{
		MerchantID: current.Merchant.ID,
		AppUserID:  current.AppUserID,
		Session:    current.Session,
	}
}

// parseMerchantRequest 解析請求；失敗時回 400 固定訊息（不回傳解析細節）。
func parseMerchantRequest(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := httpx.Parse(r, v); err != nil {
		httpx.WriteJsonCtx(r.Context(), w, http.StatusBadRequest, response.Fail(http.StatusBadRequest, messageBadRequest))
		return false
	}
	return true
}

// writeMerchantResult 業務錯誤（AppError）原樣回傳；其餘錯誤記錄後回 500，不把內部訊息帶到回應。
func writeMerchantResult(w http.ResponseWriter, r *http.Request, data any, err error) {
	if err != nil {
		var appErr *apierrors.AppError
		if !errors.As(err, &appErr) {
			logx.WithContext(r.Context()).Errorf("[merchant-api] %s %s failed: %v", r.Method, r.URL.Path, err)
			err = apierrors.ErrInternal
		}
	}
	writeResult(w, r, data, err)
}
