package handlers

import (
	"context"
	"net/http"

	"github.com/zeromicro/go-zero/core/logx"
	ecpaywebhook_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/ecpay_webhook"
)

// ECPayWebhookHandler 接收 ECPay 的伺服器端通知（public route，無 JWT）：充值付款結果、充值 ATM 取號結果、
// 購買訂單付款結果與購買訂單 ATM 取號結果。
//
// 回應格式是 ECPay 通知協定規定的純文字，不是本服務標準的 JSON envelope：
// 成功回 "1|OK"，失敗回 "0|<message>"，且兩者都是 HTTP 200。
// 改成 4xx/5xx 或 JSON 會讓 ECPay 判定通知未送達而無限重送。
type ECPayWebhookHandler struct {
	svc ecpaywebhook_service.ECPayWebhookService
}

func NewECPayWebhookHandler(svc ecpaywebhook_service.ECPayWebhookService) *ECPayWebhookHandler {
	return &ECPayWebhookHandler{svc: svc}
}

// Notify 接收法幣入金的 ECPay 付款結果通知。
//
//	@Summary		ECPay 付款結果通知
//	@Description	由 ECPay 以 form-urlencoded 呼叫，不含 JWT。所有 form 欄位皆納入 CheckMacValue 驗簽，且 MerchantID 須與本服務相同。
//	@Description	RtnCode=1 時另以綠界查詢訂單確認已付款，確認且金額與入金記錄相同才入帳；查詢失敗或未確認回 0|，由 ECPay 重送。
//	@Description	金額不符時不入帳，記一筆付款異常並回 1|OK；未開放的模擬付款不入帳並回 1|OK。
//	@Description	回應為純文字：成功 1|OK，失敗 0|錯誤訊息，HTTP 狀態碼一律 200。
//	@Tags			ecpay-webhook
//	@Accept			x-www-form-urlencoded
//	@Produce		plain
//	@Param			MerchantID		formData	string	true	"綠界商店代號"	Example(2000132)
//	@Param			MerchantTradeNo	formData	string	true	"對應 fiat_deposits.merchant_trade_no"	Example(P178495360000000)
//	@Param			RtnCode			formData	string	true	"1 為付款成功，其餘視為失敗"	Example(1)
//	@Param			TradeNo			formData	string	false	"ECPay 交易編號"	Example(2611211230001234)
//	@Param			PaymentType		formData	string	false	"付款方式"	Example(Credit_CreditCard)
//	@Param			CheckMacValue	formData	string	true	"ECPay 簽章"
//	@Success		200				{string}	string	"1|OK"
//	@Router			/webhook/ecpay/notify [post]
func (h *ECPayWebhookHandler) Notify(w http.ResponseWriter, r *http.Request) {
	h.handle(w, r, h.svc.HandleNotify)
}

// DepositPaymentInfo 接收充值的綠界 ATM 取號結果通知（PaymentInfoURL）。
//
//	@Summary		綠界充值 ATM 取號結果通知
//	@Description	由 ECPay 以 form-urlencoded 呼叫，不含 JWT。驗簽與 MerchantID 檢查同付款結果通知；查無充值訂單回 0|。
//	@Description	RtnCode=2 且充值訂單為 ATM 時，BankCode 須為 3 位數字、vAccount 為 1-16 位數字、ExpireDate 可解析、TradeAmt 等於訂單金額，
//	@Description	才以單一條件式更新寫入銀行代碼、虛擬帳號與繳費期限（只在待付款且尚未取號時寫入一次），並把付款期限延長為繳費期限加 60 分鐘（最長為現在加 3 天）。
//	@Description	不改變充值訂單狀態與錢包。其餘情況（非 2、非 ATM 訂單、格式或金額不符、已取號、已非待付款）不寫入並回 1|OK。
//	@Description	回應為純文字：成功 1|OK，失敗 0|錯誤訊息，HTTP 狀態碼一律 200。
//	@Tags			ecpay-webhook
//	@Accept			x-www-form-urlencoded
//	@Produce		plain
//	@Param			MerchantID		formData	string	true	"綠界商店代號"	Example(2000132)
//	@Param			MerchantTradeNo	formData	string	true	"對應 fiat_deposits.merchant_trade_no"	Example(P178495360000000)
//	@Param			RtnCode			formData	string	true	"ATM 取號成功為 2"	Example(2)
//	@Param			TradeAmt		formData	string	true	"交易金額，須等於充值訂單金額"	Example(1000)
//	@Param			BankCode		formData	string	true	"銀行代碼（3 位數字）"	Example(812)
//	@Param			vAccount		formData	string	true	"虛擬帳號（1-16 位數字）"	Example(9103522175887271)
//	@Param			ExpireDate		formData	string	true	"繳費期限（yyyy/MM/dd，台灣時間當日 23:59:59）"	Example(2026/12/13)
//	@Param			CheckMacValue	formData	string	true	"ECPay 簽章"
//	@Success		200				{string}	string	"1|OK"
//	@Router			/webhook/ecpay/deposit-payment-info [post]
func (h *ECPayWebhookHandler) DepositPaymentInfo(w http.ResponseWriter, r *http.Request) {
	h.handle(w, r, h.svc.HandleDepositPaymentInfo)
}

// OrderNotify 接收購買訂單的綠界付款結果通知（ReturnURL）。
//
//	@Summary		綠界訂單付款結果通知
//	@Description	由 ECPay 以 form-urlencoded 呼叫，不含 JWT。所有 form 欄位皆納入 CheckMacValue 驗簽，且 MerchantID 須與本服務相同。
//	@Description	RtnCode=1 時另以綠界查詢訂單確認已付款，確認後以查詢到的實付金額把訂單由 matched 轉為 paid；查詢失敗或未確認回 0|，由 ECPay 重送。
//	@Description	多付仍轉 paid 並記付款異常；實付金額無法換算出放行數量、訂單已不在待付款或付款嘗試已非有效時不轉狀態，記一筆付款異常並回 1|OK。RtnCode 非 1 與未開放的模擬付款不改變訂單並回 1|OK。
//	@Description	回應為純文字：成功 1|OK，失敗 0|錯誤訊息，HTTP 狀態碼一律 200。
//	@Tags			ecpay-webhook
//	@Accept			x-www-form-urlencoded
//	@Produce		plain
//	@Param			MerchantID		formData	string	true	"綠界商店代號"	Example(2000132)
//	@Param			MerchantTradeNo	formData	string	true	"付款交易號（order_payments.merchant_trade_no）"	Example(O3K9ZQ2M7X1B8C4D6E0F)
//	@Param			RtnCode			formData	string	true	"1 為付款成功"	Example(1)
//	@Param			TradeNo			formData	string	false	"綠界交易編號"	Example(2612091000000001)
//	@Param			TradeAmt		formData	string	false	"交易金額"	Example(3000)
//	@Param			SimulatePaid	formData	string	false	"1 為綠界後台模擬付款"	Example(0)
//	@Param			CheckMacValue	formData	string	true	"ECPay 簽章"
//	@Success		200				{string}	string	"1|OK"
//	@Router			/webhook/ecpay/order-notify [post]
func (h *ECPayWebhookHandler) OrderNotify(w http.ResponseWriter, r *http.Request) {
	h.handle(w, r, h.svc.HandleOrderNotify)
}

// OrderPaymentInfo 接收購買訂單的綠界 ATM 取號結果通知（PaymentInfoURL）。
//
//	@Summary		綠界訂單 ATM 取號結果通知
//	@Description	由 ECPay 以 form-urlencoded 呼叫，不含 JWT。驗簽與 MerchantID 檢查同付款結果通知。
//	@Description	RtnCode=2 且為 ATM 付款嘗試時記錄銀行代碼、虛擬帳號與繳費期限（限 pending 的付款嘗試），不改變訂單狀態。
//	@Description	回應為純文字：成功 1|OK，失敗 0|錯誤訊息，HTTP 狀態碼一律 200。
//	@Tags			ecpay-webhook
//	@Accept			x-www-form-urlencoded
//	@Produce		plain
//	@Param			MerchantID		formData	string	true	"綠界商店代號"	Example(2000132)
//	@Param			MerchantTradeNo	formData	string	true	"付款交易號"	Example(O3K9ZQ2M7X1B8C4D6E0F)
//	@Param			RtnCode			formData	string	true	"ATM 取號成功為 2"	Example(2)
//	@Param			BankCode		formData	string	false	"銀行代碼"	Example(812)
//	@Param			vAccount		formData	string	false	"虛擬帳號"	Example(9103522175887271)
//	@Param			ExpireDate		formData	string	false	"繳費期限（yyyy/MM/dd）"	Example(2026/12/10)
//	@Param			CheckMacValue	formData	string	true	"ECPay 簽章"
//	@Success		200				{string}	string	"1|OK"
//	@Router			/webhook/ecpay/order-payment-info [post]
func (h *ECPayWebhookHandler) OrderPaymentInfo(w http.ResponseWriter, r *http.Request) {
	h.handle(w, r, h.svc.HandleOrderPaymentInfo)
}

// handle 解析 form 後交給 svc，並以 ECPay 通知協定回應。
func (h *ECPayWebhookHandler) handle(w http.ResponseWriter, r *http.Request,
	process func(ctx context.Context, params map[string]string) (bool, string)) {
	if err := r.ParseForm(); err != nil {
		logx.WithContext(r.Context()).Errorf("[ecpay-webhook] ParseForm: %v", err)
		writeECPayResponse(w, "0|parse error")
		return
	}

	// 所有 form 欄位都要納入驗簽，不能只擷取已知欄位：
	// CheckMacValue 是對整組參數計算的，ECPay 未來新增欄位時白名單會讓驗簽全面失敗。
	params := make(map[string]string, len(r.Form))
	for k, vs := range r.Form {
		if len(vs) > 0 {
			params[k] = vs[0]
		}
	}

	ok, message := process(r.Context(), params)
	if ok {
		writeECPayResponse(w, "1|OK")
		return
	}
	writeECPayResponse(w, "0|"+message)
}

// writeECPayResponse 以 ECPay 要求的純文字格式回應，狀態碼一律 200。
func writeECPayResponse(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(body)); err != nil {
		logx.Errorf("[ecpay-webhook] write response: %v", err)
	}
}
