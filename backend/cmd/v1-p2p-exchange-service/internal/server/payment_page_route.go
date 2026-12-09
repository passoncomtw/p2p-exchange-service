package server

import (
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/rest/httpx"

	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
)

// 付款頁（/pay/ecpay/<token>）的路徑含一次性連結代碼，回應含付款表單：go-zero 的請求日誌會記錄路徑，
// 5xx 時還會寫入請求內容，因此 /pay/ecpay 之下的所有請求（不分方法與狀態碼）由 paymentPageRouter
// 在進入 go-zero router 之前攔截，改用不記錄請求的復原與逾時。
const (
	paymentPagePathRoot = "/pay/ecpay"
	// paymentPageTimeout 付款頁的處理逾時（一次 Redis 與兩次資料庫查詢）。
	paymentPageTimeout = 10 * time.Second
)

// paymentPageRouter 把 /pay/ecpay 及其下的路徑（正規化並忽略大小寫後比對）交給 page，其餘請求交給原本的 router。
type paymentPageRouter struct {
	httpx.Router
	page http.Handler
}

func newPaymentPageRouter(inner httpx.Router, page http.Handler) *paymentPageRouter {
	return &paymentPageRouter{Router: inner, page: page}
}

func (p *paymentPageRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if isPaymentPagePath(r.URL.Path) {
		p.page.ServeHTTP(w, r)
		return
	}
	p.Router.ServeHTTP(w, r)
}

func isPaymentPagePath(p string) bool {
	cleaned := strings.ToLower(path.Clean("/" + p))
	return cleaned == paymentPagePathRoot || strings.HasPrefix(cleaned, paymentPagePathRoot+"/")
}

// newPaymentPageRoute 組出付款頁路由：共用標頭 → 復原（不記錄請求）→ 逾時 → handler。
func newPaymentPageRoute(page http.Handler, timeout time.Duration) http.Handler {
	timed := http.TimeoutHandler(page, timeout, handlers.PaymentPageUnavailableBody)
	recovered := recoverWithoutRequestDump("[payment-page] handler panic", timed, func(w http.ResponseWriter, _ *http.Request) {
		handlers.WritePaymentPageError(w, http.StatusInternalServerError, handlers.PaymentPageUnavailableBody)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.SetPaymentPageBaseHeaders(w.Header())
		recovered.ServeHTTP(w, r)
	})
}
