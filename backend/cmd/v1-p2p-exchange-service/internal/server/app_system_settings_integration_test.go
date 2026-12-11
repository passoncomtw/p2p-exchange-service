package server

// App 查詢交易限制（GET /app/system-settings）的 PostgreSQL 整合測試：以正式的 appRoutes、rest.WithJwt、handler、
// 服務與 repository 接 TEST_DATABASE_DSN 指向的資料庫；未設定時略過。
// 測試會修改 system_settings 的信用卡充值上下限（其他測試的設定重設不涉及這兩欄），結束時還原原值。

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"sort"
	"testing"

	"github.com/golang-jwt/jwt/v4"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/zeromicro/go-zero/core/stores/sqlx"

	systemsettingrepo "p2p-exchange/cmd/v1-p2p-exchange-service/internal/repository/system_setting"
	"p2p-exchange/cmd/v1-p2p-exchange-service/internal/server/handlers"
	systemsetting_service "p2p-exchange/cmd/v1-p2p-exchange-service/internal/service/system_setting"
)

// appSettingKeys App 回應 data 應恰好包含的欄位。
var appSettingKeys = []string{
	"cardDepositMaxFiat",
	"cardDepositMinFiat",
	"maxActiveOrders",
	"maxDailyCancellations",
	"orderMaxFiat",
	"orderMinFiat",
	"paymentTimeLimitMinutes",
	"releaseTimeoutMinutes",
}

// getAppSettings 帶 token 呼叫 GET /app/system-settings，回傳狀態碼與 data。
func getAppSettings(t *testing.T, base, token string) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, base+"/app/system-settings", nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Data map[string]any `json:"data"`
	}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("decode %s: %v", raw, err)
		}
	}
	return resp.StatusCode, body.Data
}

func TestAppSystemSettingsIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN not set; skipping app system settings integration test")
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close(ctx) })

	var origMin, origMax string
	if err := db.QueryRow(ctx, `SELECT card_deposit_min_fiat::text, card_deposit_max_fiat::text FROM system_settings WHERE id = 1`).
		Scan(&origMin, &origMax); err != nil {
		t.Fatalf("read original settings: %v", err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(ctx, `UPDATE system_settings SET card_deposit_min_fiat = $1::numeric, card_deposit_max_fiat = $2::numeric WHERE id = 1`,
			origMin, origMax); err != nil {
			t.Errorf("restore settings: %v", err)
		}
	})

	// go-zero 依 DSN 共用連線池，同套件其他測試也使用同一個 DSN，因此不在此關閉。
	conn := sqlx.NewSqlConn("pgx", dsn)
	// 匯率服務傳 nil：GetPublic 不得查詢匯率狀態，否則會 panic。
	svc := systemsetting_service.New(conn, systemsettingrepo.New(conn), nil)
	base := startAppRoutesServer(t, Params{SystemSettingHandler: handlers.NewSystemSettingHandler(svc)})
	token := signToken(t, testAppSecret, jwt.MapClaims{"uid": 11})

	if code, _ := getAppSettings(t, base, ""); code != http.StatusUnauthorized {
		t.Fatalf("without token: got %d, want 401", code)
	}

	code, data := getAppSettings(t, base, token)
	if code != http.StatusOK {
		t.Fatalf("with token: got %d, want 200", code)
	}
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) != len(appSettingKeys) {
		t.Fatalf("data keys = %v, want exactly %v", keys, appSettingKeys)
	}
	for i := range keys {
		if keys[i] != appSettingKeys[i] {
			t.Fatalf("data keys = %v, want exactly %v", keys, appSettingKeys)
		}
	}
	if _, ok := data["withdrawAutoApproveThreshold"]; ok {
		t.Fatal("App settings must not expose withdrawAutoApproveThreshold")
	}
	var releaseTimeout int64
	if err := db.QueryRow(ctx, `SELECT release_timeout_minutes FROM system_settings WHERE id = 1`).Scan(&releaseTimeout); err != nil {
		t.Fatal(err)
	}
	if got, ok := data["releaseTimeoutMinutes"].(float64); !ok || int64(got) != releaseTimeout {
		t.Fatalf("releaseTimeoutMinutes = %#v, want %d", data["releaseTimeoutMinutes"], releaseTimeout)
	}
	for _, k := range []string{"orderMinFiat", "orderMaxFiat", "cardDepositMinFiat", "cardDepositMaxFiat"} {
		if _, ok := data[k].(string); !ok {
			t.Errorf("%s = %#v, want a decimal string", k, data[k])
		}
	}

	newMin, newMax := "123.45", "6789.5"
	if data["cardDepositMinFiat"] == newMin {
		newMin = "234.5"
	}
	if data["cardDepositMaxFiat"] == newMax {
		newMax = "5678.25"
	}
	if _, err := db.Exec(ctx, `UPDATE system_settings SET card_deposit_min_fiat = $1::numeric, card_deposit_max_fiat = $2::numeric WHERE id = 1`,
		newMin, newMax); err != nil {
		t.Fatalf("update settings: %v", err)
	}
	code, data = getAppSettings(t, base, token)
	if code != http.StatusOK {
		t.Fatalf("after update: got %d, want 200", code)
	}
	if data["cardDepositMinFiat"] != newMin || data["cardDepositMaxFiat"] != newMax {
		t.Fatalf("after update: cardDepositMinFiat=%v cardDepositMaxFiat=%v, want %s / %s",
			data["cardDepositMinFiat"], data["cardDepositMaxFiat"], newMin, newMax)
	}
}
