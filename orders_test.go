package arseeding

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/everFinance/arseeding/schema"
	"github.com/everFinance/goar/utils"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestLegacyOrderResponses(t *testing.T) {
	w := NewSqliteDb(t.TempDir())
	db, err := w.Db.DB()
	require.NoError(t, err)
	defer db.Close()
	require.NoError(t, w.Migrate(false))

	const key = "test-upload-key"
	signer := utils.Base64Encode(make([]byte, 32))
	orders := make([]schema.Order, 201)
	for i := range orders {
		orders[i] = schema.Order{
			ItemId: strconv.Itoa(i + 1), Signer: signer, SignType: 1,
			ApiKey: key, PaymentStatus: schema.SuccPayment, OnChainStatus: schema.SuccOnChain,
		}
	}
	orders[200].ApiKey = uploadKeyID(key)
	orders[200].OnChainStatus = schema.FailedOnChain
	require.NoError(t, w.Db.Create(&orders).Error)

	s := &Arseeding{wdb: w, engine: gin.New(), uploadKey: key}
	s.registerRoutes()
	get := func(path string) []map[string]any {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if !strings.HasPrefix(path, "/bundle/orders/") {
			req.Header.Set("X-API-KEY", key)
		}
		res := httptest.NewRecorder()
		s.engine.ServeHTTP(res, req)
		require.Equal(t, http.StatusOK, res.Code)
		require.NotContains(t, res.Body.String(), key)
		require.NotContains(t, res.Body.String(), uploadKeyID(key))
		var result []map[string]any
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &result))
		return result
	}

	byKey := get("/bundle/orders")
	require.Len(t, byKey, 201)
	path := "/bundle/orders/" + signer
	bySigner := get(path)
	require.Len(t, bySigner, 200)
	require.Equal(t, byKey[:200], bySigner)
	require.Equal(t, byKey[200:], get(path+"?cursorId=2"))
	require.Equal(t, byKey[1:3], get(path+"?cursorId=201&num=2"))
	require.Equal(t, byKey[200:], get("/bundle/orders?sort=ASC&size=1"))

	first := byKey[0]
	fields := make([]string, 0, len(first))
	for name := range first {
		fields = append(fields, name)
	}
	require.ElementsMatch(t, []string{
		"id", "createdAt", "updatedAt", "itemId", "signer", "signType", "size",
		"currency", "decimals", "fee", "paymentExpiredTime", "expectedBlock",
		"paymentStatus", "paymentId", "onChainStatus",
	}, fields)
	require.Equal(t, signer, first["signer"])
	require.Equal(t, float64(1), first["signType"])
	require.Equal(t, "201", first["itemId"])
	require.Equal(t, schema.FailedOnChain, first["onChainStatus"])
	require.NotEmpty(t, first["createdAt"])
	require.NotEmpty(t, first["updatedAt"])
}
