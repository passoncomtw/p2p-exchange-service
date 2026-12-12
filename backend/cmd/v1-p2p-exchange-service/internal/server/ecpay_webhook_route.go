package server

import (
	"net/http"
	"path"
	"time"

	"github.com/zeromicro/go-zero/rest/httpx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	"p2p-exchange/pkg/ecpay"
)

// 綠界伺服器端通知（/webhook/ecpay/*）與送審實名資料相同，不經 go-zero 的路由中介層：
// 通知內容含簽章與付款帳號資訊，不寫入日誌；處理時間須涵蓋事務外的綠界查詢（ecpay.QueryTimeout），
// 超過 go-zero 預設的路由逾時。這些路由由 ecpayWebhookRouter 在進入 go-zero router 之前攔截，
// 改用不記錄請求內容的復原、請求大小限制與逾時。
const (
	ecpayNotifyPath      = "/webhook/ecpay/notify"
	ecpayOrderNotifyPath = "/webhook/ecpay/order-notify"
	ecpayPaymentInfoPath = "/webhook/ecpay/order-payment-info"
	// ecpayDepositPaymentInfoPath 充值 ATM 取號結果通知，與 fiatdeposit_service.PaymentInfoPath 相同。
	ecpayDepositPaymentInfoPath = "/webhook/ecpay/deposit-payment-info"

	// ecpayWebhookTimeout 綠界通知的處理逾時：綠界查詢逾時加上資料庫事務的餘裕。
	// 須不超過 extendNetworkTimeouts 放寬後的讀寫逾時（kycSubmitTimeout）。
	ecpayWebhookTimeout = ecpay.QueryTimeout + 10*time.Second
)

// 逾時與 panic 時的回應：非 1|OK，綠界會依其重送規則再次通知。
const (
	ecpayWebhookTimeoutBody = "0|timeout"
	ecpayWebhookPanicBody   = "0|internal error"
)

// ecpayWebhookRouter 把 POST 綠界通知路徑（路徑正規化後比對）交給對應的 handler，其餘請求交給原本的 router。
type ecpayWebhookRouter struct {
	httpx.Router
	routes map[string]http.Handler
}

func newECPayWebhookRouter(inner httpx.Router, routes map[string]http.Handler) *ecpayWebhookRouter {
	return &ecpayWebhookRouter{Router: inner, routes: routes}
}

func (e *ecpayWebhookRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if h, ok := e.routes[path.Clean(r.URL.Path)]; ok {
			h.ServeHTTP(w, r)
			return
		}
	}
	e.Router.ServeHTTP(w, r)
}

// newECPayWebhookRoutes 組出四條綠界通知路由：復原（不記錄請求）→ 請求大小限制 → 逾時 → handler。
// maxBytes 沿用 go-zero 的請求大小上限設定（<= 0 表示不限制）。
func newECPayWebhookRoutes(h *handlers.ECPayWebhookHandler, maxBytes int64, timeout time.Duration) map[string]http.Handler {
	wrap := func(next http.HandlerFunc) http.Handler {
		timed := http.TimeoutHandler(next, timeout, ecpayWebhookTimeoutBody)
		return recoverWithoutRequestDump("[ecpay-webhook] handler panic", limitRequestBody(maxBytes, timed), writeECPayPanic)
	}
	return map[string]http.Handler{
		ecpayNotifyPath:      wrap(h.Notify),
		ecpayOrderNotifyPath: wrap(h.OrderNotify),
		ecpayPaymentInfoPath: wrap(h.OrderPaymentInfo),

		ecpayDepositPaymentInfoPath: wrap(h.DepositPaymentInfo),
	}
}

// ecpayWebhookMaxBytes 與 go-zero 套用在一般路由的請求大小上限相同。
func ecpayWebhookMaxBytes(middlewareEnabled bool, maxBytes int64) int64 {
	if !middlewareEnabled {
		return 0
	}
	return maxBytes
}

// limitRequestBody 宣告長度超過上限時回 413（不記錄請求），並限制實際讀取的長度。
func limitRequestBody(maxBytes int64, next http.Handler) http.Handler {
	if maxBytes <= 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > maxBytes {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
		next.ServeHTTP(w, r)
	})
}

func writeECPayPanic(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusInternalServerError)
	_, _ = w.Write([]byte(ecpayWebhookPanicBody))
}
