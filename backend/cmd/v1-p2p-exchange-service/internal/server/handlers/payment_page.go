package handlers

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/config"
	fiatdeposit_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/fiat_deposit"
	orderpayment_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/order_payment"
)

// 付款頁的回應標頭。錯誤頁與逾時頁使用 paymentPageErrorCSP；成功頁另允許帶 nonce 的自動送出腳本，
// 且表單只能送往綠界的來源。
const (
	paymentPageErrorCSP = "default-src 'none'; frame-ancestors 'none'"
	paymentPageCSPFmt   = "default-src 'none'; script-src 'nonce-%s'; form-action %s; frame-ancestors 'none'"
)

// 付款頁的錯誤頁內容。各種無效情況（連結不存在、已使用、已過期、訂單已不可付款）刻意使用同一個 404 頁面。
const (
	PaymentPageNotFoundBody = `<!DOCTYPE html>
<html lang="zh-Hant"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>付款連結無效</title></head>
<body><h1>付款連結無效</h1><p>此付款連結已失效或不存在，請回到 App 重新點選「前往付款頁」。</p></body></html>
`
	PaymentPageUnavailableBody = `<!DOCTYPE html>
<html lang="zh-Hant"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>暫時無法開啟付款頁</title></head>
<body><h1>暫時無法開啟付款頁</h1><p>請稍後回到 App 重新點選「前往付款頁」。</p></body></html>
`
)

// 付款頁上的付款規則說明：訂單付款與充值（信用卡或 ATM）各一。
const (
	paymentPageNotice = "請轉入與訂單完全相同的金額；少付依實付金額計算放行數量，多付部分由客服人工處理；逾時後付款不會成交，以人工退款處理。"
	depositPageNotice = "充值：付款成功後依實付金額與建立訂單時的匯率換算 USDT 入帳；逾期後付款不會入帳，以人工處理。"
)

// formActionOrigin CSP form-action 只接受 scheme://host[:port]，避免設定值把其他指令帶進 CSP。
var formActionOrigin = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:[0-9]{1,5})?$`)

var paymentPageTemplate = template.Must(template.New("payment-page").Parse(`<!DOCTYPE html>
<html lang="zh-Hant">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>前往綠界付款</title>
</head>
<body>
<h1>前往綠界付款</h1>
<p>付款方式：{{.MethodLabel}}</p>
<p>應付金額：新台幣 {{.Amount}} 元</p>
<p>{{.Notice}}</p>
<form id="ecpay-form" method="post" action="{{.Action}}" accept-charset="UTF-8">
{{- range .Fields}}
<input type="hidden" name="{{.Name}}" value="{{.Value}}">
{{- end}}
<button type="submit">前往綠界付款</button>
</form>
<script nonce="{{.Nonce}}">HTMLFormElement.prototype.submit.call(document.getElementById("ecpay-form"));</script>
</body>
</html>
`))

type paymentPageField struct{ Name, Value string }

type paymentPageView struct {
	MethodLabel string
	Amount      int64
	Notice      string
	Action      string
	Fields      []paymentPageField
	Nonce       string
}

var paymentMethodLabels = map[string]string{"atm": "ATM 轉帳", "credit": "信用卡"}

// PaymentPageHandler 綠界付款頁（不需 JWT）：以一次性連結代碼取出付款表單，輸出自動送往綠界的 POST 表單。
// 訂單付款頁為 GET /pay/ecpay/<token>、充值付款頁為 GET /pay/ecpay/deposit/<token>，兩者的代碼各自存放、互不相通。
// 不記錄請求路徑與表單內容。
type PaymentPageHandler struct {
	cfg      *config.Config
	svc      orderpayment_service.OrderPaymentService
	deposits fiatdeposit_service.FiatDepositService
}

// NewPaymentPageHandler deposits 為 nil 時充值付款頁一律 404。
func NewPaymentPageHandler(cfg *config.Config, svc orderpayment_service.OrderPaymentService, deposits fiatdeposit_service.FiatDepositService) *PaymentPageHandler {
	return &PaymentPageHandler{cfg: cfg, svc: svc, deposits: deposits}
}

// SetPaymentPageBaseHeaders 設定付款頁所有回應（含錯誤、逾時與 panic）共用的標頭，並移除跨來源存取標頭。
func SetPaymentPageBaseHeaders(h http.Header) {
	for k := range h {
		if strings.HasPrefix(k, "Access-Control-") {
			h.Del(k)
		}
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", paymentPageErrorCSP)
}

// WritePaymentPageError 以共用標頭輸出錯誤頁。
func WritePaymentPageError(w http.ResponseWriter, status int, body string) {
	SetPaymentPageBaseHeaders(w.Header())
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

// ServeHTTP 付款頁。
//
//	@Summary		綠界付款頁
//	@Description	App 以瀏覽器開啟 POST /app/orders/{id}/payment 回傳的 pageUrl。不需 JWT；連結 5 分鐘內有效且只能開啟一次。
//	@Description	回傳 HTML：自動以 POST 表單導向綠界，另有可手動點擊的送出鈕。連結無效、已使用、已過期，或付款嘗試與訂單已不可付款時一律回相同的 404 頁面。
//	@Tags			app-orders
//	@Produce		html
//	@Param			token	path	string	true	"付款頁連結代碼"
//	@Success		200	{string}	string	"付款頁"
//	@Failure		404	{string}	string	"付款連結無效"
//	@Failure		503	{string}	string	"暫時無法開啟付款頁"
//	@Router			/pay/ecpay/{token} [get]
func (h *PaymentPageHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	kind, token, ok := paymentPageToken(r)
	if !ok {
		WritePaymentPageError(w, http.StatusNotFound, PaymentPageNotFoundBody)
		return
	}
	origin, ok := ecpayFormOrigin(h.cfg.ECPay.BaseURL)
	if !ok {
		logx.WithContext(r.Context()).Error("[payment-page] ECPay BaseURL is not a valid origin")
		WritePaymentPageError(w, http.StatusServiceUnavailable, PaymentPageUnavailableBody)
		return
	}
	page, notice, err := h.redeem(r.Context(), kind, token)
	if err != nil {
		if errors.Is(err, orderpayment_service.ErrPaymentPageNotFound) {
			WritePaymentPageError(w, http.StatusNotFound, PaymentPageNotFoundBody)
			return
		}
		logx.WithContext(r.Context()).Errorf("[payment-page] redeem: %v", err)
		WritePaymentPageError(w, http.StatusServiceUnavailable, PaymentPageUnavailableBody)
		return
	}
	nonce, err := newCSPNonce()
	if err != nil {
		logx.WithContext(r.Context()).Errorf("[payment-page] nonce: %v", err)
		WritePaymentPageError(w, http.StatusServiceUnavailable, PaymentPageUnavailableBody)
		return
	}

	var body strings.Builder
	if err := paymentPageTemplate.Execute(&body, paymentPageView{
		MethodLabel: paymentMethodLabels[page.Method],
		Amount:      page.Amount,
		Notice:      notice,
		Action:      page.Action,
		Fields:      sortedFields(page.Fields),
		Nonce:       nonce,
	}); err != nil {
		logx.WithContext(r.Context()).Errorf("[payment-page] render: %v", err)
		WritePaymentPageError(w, http.StatusServiceUnavailable, PaymentPageUnavailableBody)
		return
	}
	SetPaymentPageBaseHeaders(w.Header())
	w.Header().Set("Content-Security-Policy", fmt.Sprintf(paymentPageCSPFmt, nonce, origin))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body.String()))
}

// DepositPage 充值付款頁（GET /pay/ecpay/deposit/{token}）。實際請求由 paymentPageRouter 交給 ServeHTTP，
// 與訂單付款頁共用標頭、CSP、逾時與不記錄請求的復原；本方法只為 API 文件標示路由。
//
//	@Summary		綠界充值付款頁
//	@Description	App 以瀏覽器開啟 POST /app/wallets/fiat/deposit 回傳的 paymentUrl。不需 JWT；連結 5 分鐘內有效且只能開啟一次。
//	@Description	回傳 HTML：自動以 POST 表單導向綠界付款頁（信用卡為 ChoosePayment=Credit；ATM 為 ChoosePayment=ATM、繳費期限 1 天），另有可手動點擊的送出鈕。
//	@Description	連結無效、已使用、已過期，或充值訂單已非待付款、已逾付款期限時一律回相同的 404 頁面；訂單付款頁的連結代碼在此無效。
//	@Tags			app-fiat-deposit
//	@Produce		html
//	@Param			token	path	string	true	"充值付款頁連結代碼"
//	@Success		200	{string}	string	"付款頁"
//	@Failure		404	{string}	string	"付款連結無效"
//	@Failure		503	{string}	string	"暫時無法開啟付款頁"
//	@Router			/pay/ecpay/deposit/{token} [get]
func (h *PaymentPageHandler) DepositPage(w http.ResponseWriter, r *http.Request) {
	h.ServeHTTP(w, r)
}

// 付款頁種類。
const (
	pageKindOrder = iota
	pageKindDeposit
)

// redeem 依付款頁種類取出付款表單與說明文字。
func (h *PaymentPageHandler) redeem(ctx context.Context, kind int, token string) (*orderpayment_service.PaymentPage, string, error) {
	if kind == pageKindDeposit {
		if h.deposits == nil {
			return nil, "", orderpayment_service.ErrPaymentPageNotFound
		}
		page, err := h.deposits.RedeemDepositPage(ctx, token)
		return page, depositPageNotice, err
	}
	page, err := h.svc.RedeemPaymentPage(ctx, token)
	return page, paymentPageNotice, err
}

// paymentPageToken 只接受 GET /pay/ecpay/<token>（訂單付款）與 GET /pay/ecpay/deposit/<token>（充值），
// 路徑正規化後代碼恰好一段。
func paymentPageToken(r *http.Request) (int, string, bool) {
	if r.Method != http.MethodGet {
		return 0, "", false
	}
	cleaned := path.Clean("/" + r.URL.Path)
	kind := pageKindOrder
	rest, ok := strings.CutPrefix(cleaned, fiatdeposit_service.DepositPagePathPrefix)
	if ok {
		kind = pageKindDeposit
	} else {
		rest, ok = strings.CutPrefix(cleaned, orderpayment_service.PaymentPagePathPrefix)
	}
	if !ok || rest == "" || strings.Contains(rest, "/") {
		return 0, "", false
	}
	return kind, rest, true
}

// ecpayFormOrigin 由綠界 BaseURL 取出 scheme://host[:port]。
func ecpayFormOrigin(baseURL string) (string, bool) {
	u, err := url.Parse(baseURL)
	if err != nil {
		return "", false
	}
	origin := u.Scheme + "://" + u.Host
	return origin, formActionOrigin.MatchString(origin)
}

func newCSPNonce() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func sortedFields(fields map[string]string) []paymentPageField {
	out := make([]paymentPageField, 0, len(fields))
	for k, v := range fields {
		out = append(out, paymentPageField{Name: k, Value: v})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
