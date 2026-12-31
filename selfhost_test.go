package arseeding

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/everFinance/arseeding/schema"
	"github.com/everFinance/goar"
	"github.com/everFinance/goar/types"
	"github.com/everFinance/goar/utils"
	"github.com/everFinance/gojwk"
	"github.com/stretchr/testify/require"
)

func TestSelfHostedUpload(t *testing.T) {
	submitted := make(chan types.Transaction, 1)
	node := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") != "" {
			t.Error("forwarded upload key")
		}
		switch r.URL.Path {
		case "/info":
			io.WriteString(w, `{"height":123}`)
		case "/price/0":
			io.WriteString(w, "100")
		case "/price/1":
			io.WriteString(w, "125")
		case "/tx_anchor":
			io.WriteString(w, utils.Base64Encode(make([]byte, 48)))
		case "/tx":
			var tx types.Transaction
			if err := json.NewDecoder(r.Body).Decode(&tx); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			submitted <- tx
			w.WriteHeader(200)
		case "/chunk":
			w.WriteHeader(200)
		case "/tx/missing":
			io.WriteString(w, "from configured node")
		default:
			if strings.HasPrefix(r.URL.Path, "/price/") {
				io.WriteString(w, "150")
				return
			}
			if strings.HasSuffix(r.URL.Path, "/status") {
				io.WriteString(w, `{"block_height":124,"number_of_confirmations":5}`)
				return
			}
			t.Errorf("unexpected upstream path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer node.Close()

	private, err := rsa.GenerateKey(rand.Reader, 4096)
	require.NoError(t, err)
	jwk, err := gojwk.PrivateKey(private)
	require.NoError(t, err)
	wallet, err := gojwk.Marshal(jwk)
	require.NoError(t, err)
	root := t.TempDir()
	sqlDir := filepath.Join(root, "sql")
	boltDir := filepath.Join(root, "bolt")
	start := func(key string) *Arseeding {
		service := New(boltDir, "", sqlDir, true, "", string(wallet), node.URL, "", key, false, false,
			false, "", "", "", "", "", false, false, "", "", "", "", false, "", ":8080", nil)
		service.registerRoutes()
		return service
	}
	stop := func(s *Arseeding) {
		s.Close()
		s.config.Close()
		db, err := s.wdb.Db.DB()
		require.NoError(t, err)
		require.NoError(t, db.Close())
	}

	s := start("")
	request := func(method, path, key string, body []byte) *httptest.ResponseRecorder {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		r := httptest.NewRequest(method, path, bytes.NewReader(body)).WithContext(ctx)
		if key != "" {
			r.Header.Set("X-API-KEY", key)
		}
		r.Header.Set("Content-Type", "application/octet-stream")
		w := httptest.NewRecorder()
		s.engine.ServeHTTP(w, r)
		return w
	}
	const path = "/bundle/data?Content-Type=application/json&Tag=a&Tag=b"
	const key = "CaseSensitive"
	data := []byte(`{"hello":"world"}`)
	require.Equal(t, 400, request("POST", path, key, data).Code)
	var info struct{ Version string }
	require.NoError(t, json.Unmarshal(request("GET", "/", "", nil).Body.Bytes(), &info))
	require.Equal(t, Version, info.Version)
	require.Empty(t, s.cache.GetPeers())
	require.Equal(t, []string{node.URL}, s.broadcastTargets())
	require.Equal(t, "from configured node", request("GET", "/tx/missing", key, nil).Body.String())
	for _, table := range []string{"token_prices", "receipt_ever_txes", "auto_api_keys", "api_keys", "order_statistics"} {
		require.False(t, s.wdb.Db.Migrator().HasTable(table), table)
	}
	require.False(t, s.wdb.Db.Migrator().HasColumn(&schema.Order{}, "kafka"))
	for _, column := range []string{"kafka", "block_id", "block_height"} {
		require.False(t, s.wdb.Db.Migrator().HasColumn(&schema.OnChainTx{}, column), column)
	}
	for _, route := range []string{"/statistic/realtime", "/statistic/range"} {
		require.Equal(t, http.StatusNotFound, request("GET", route, "", nil).Code, route)
	}
	require.NoError(t, s.wdb.Db.Exec("CREATE TABLE api_keys (key text, description text)").Error)
	require.NoError(t, s.wdb.Db.Exec("INSERT INTO api_keys VALUES (?, 'legacy')", key).Error)
	require.NoError(t, s.wdb.InsertOrder(schema.Order{ItemId: "legacy", ApiKey: key, OnChainStatus: "success", PaymentStatus: "paid"}))
	stop(s)

	s = start("")
	for _, bad := range []string{"", " ", "casesensitive", "other"} {
		res := request("POST", path, bad, data)
		require.Equal(t, 400, res.Code)
		require.JSONEq(t, `{"error":"Wrong X-API-KEY"}`, res.Body.String())
	}
	for _, route := range []string{"/bundle/tx", "/bundle/tx/signData?Content-Type=text/plain"} {
		require.Equal(t, 400, request("POST", route, "", data).Code)
	}
	require.Equal(t, 400, request("GET", "/bundle/orders", "", nil).Code)
	require.Equal(t, 400, request("POST", "/bundle/data", key, data).Code)
	require.Equal(t, 404, request("POST", "/bundle/data/USDC", key, data).Code)
	require.Equal(t, 404, request("GET", "/bundle/fees", key, nil).Code)
	require.Equal(t, 404, request("GET", "/apikey_info/address", key, nil).Code)

	upload := func(body []byte) string {
		res := request("POST", path, key, body)
		require.Equal(t, 200, res.Code, res.Body.String())
		var reply schema.RespItemId
		require.NoError(t, json.Unmarshal(res.Body.Bytes(), &reply))
		require.NotEmpty(t, reply.ItemId)
		_, encoded, err := s.store.LoadItemBinary(reply.ItemId)
		require.NoError(t, err)
		require.Equal(t, int64(len(encoded)), reply.Size)
		require.Greater(t, reply.Size, int64(len(body)))
		item, err := utils.DecodeBundleItem(encoded)
		require.NoError(t, err)
		require.NoError(t, utils.VerifyBundleItem(*item))
		require.Len(t, item.Tags, 3)
		require.Equal(t, "application/json", getTagValue(item.Tags, "Content-Type"))
		require.Equal(t, body, request("GET", "/"+reply.ItemId, "", nil).Body.Bytes())
		return reply.ItemId
	}
	id := upload(data)
	orders, err := s.wdb.GetNeedOnChainOrders()
	require.NoError(t, err)
	require.Len(t, orders, 1)
	require.Equal(t, id, orders[0].ItemId)
	require.Equal(t, uploadKeyID(key), orders[0].ApiKey)
	require.Empty(t, orders[0].Fee)
	require.Equal(t, int64(173), orders[0].ExpectedBlock)
	res := request("GET", "/bundle/orders", key, nil)
	require.Equal(t, 200, res.Code)
	require.NotContains(t, res.Body.String(), key)
	require.Contains(t, res.Body.String(), "legacy")
	require.Contains(t, res.Body.String(), id)
	s.onChainBundleItems()
	require.Len(t, submitted, 1)
	tx := <-submitted
	require.Empty(t, tx.Target)
	require.Equal(t, "0", tx.Quantity)
	require.Equal(t, "150", tx.Reward)
	tags, err := utils.TagsDecode(tx.Tags)
	require.NoError(t, err)
	require.Equal(t, "Bundle", getTagValue(tags, "Action"))
	require.Equal(t, strings.TrimPrefix(Version, "v"), getTagValue(tags, "App-Version"))
	require.Empty(t, getTagValue(tags, "Contract"))
	require.Empty(t, getTagValue(tags, "Input"))
	pending, err := s.wdb.GetArTxByStatus("pending")
	require.NoError(t, err)
	require.Len(t, pending, 1)
	require.Equal(t, tx.ID, pending[0].ArId)
	s.watchArTx()
	confirmedTxs, err := s.wdb.GetArTxByStatus(schema.SuccOnChain)
	require.NoError(t, err)
	require.Len(t, confirmedTxs, 1)
	require.Equal(t, tx.ID, confirmedTxs[0].ArId)
	var confirmed schema.Order
	require.NoError(t, s.wdb.Db.Where("item_id = ?", id).First(&confirmed).Error)
	require.Equal(t, "success", confirmed.OnChainStatus)

	require.NoError(t, s.wdb.Db.Exec("DELETE FROM api_keys").Error)
	require.Equal(t, 400, request("POST", path, key, data).Code)
	require.NoError(t, s.wdb.Db.Exec("INSERT INTO api_keys VALUES ('other','legacy')").Error)
	stop(s)

	s = start(key)
	defer stop(s)
	require.Equal(t, 400, request("POST", path, "other", data).Code)
	require.Equal(t, data, request("GET", "/"+id, "", nil).Body.Bytes())
	upload(bytes.Repeat([]byte(" "), schema.AllowStreamMinItemSize+1))
	signed, err := s.bundlerItemSigner.CreateAndSignItem(data, "", "", nil)
	require.NoError(t, err)
	res = request("POST", "/bundle/tx", key, signed.ItemBinary)
	require.Equal(t, 200, res.Code, res.Body.String())
	require.Contains(t, res.Body.String(), signed.Id)
	count := int64(0)
	require.NoError(t, s.wdb.Db.Model(&schema.Order{}).Count(&count).Error)
	require.Equal(t, int64(4), count, "unexpected orders after restart")
}

// The old S3 layout uses the unmodified item ID in two separate buckets.
func TestSelfHostedLegacyS3(t *testing.T) {
	private, err := rsa.GenerateKey(rand.Reader, 4096)
	require.NoError(t, err)
	signer, err := goar.NewItemSigner(goar.NewSignerByPrivateKey(private))
	require.NoError(t, err)
	payload := []byte("stored before upgrade")
	item, err := signer.CreateAndSignItem(payload, "", "", []types.Tag{{Name: "Content-Type", Value: "text/plain"}})
	require.NoError(t, err)
	item.Data = ""
	meta, err := json.Marshal(item)
	require.NoError(t, err)
	objects := map[string][]byte{
		"/legacy-bundle-item-meta/" + item.Id:   meta,
		"/legacy-bundle-item-binary/" + item.Id: item.ItemBinary,
	}
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSuffix(r.URL.Path, "/")
		if r.Method == "HEAD" && strings.Count(name, "/") == 1 {
			w.WriteHeader(http.StatusOK)
			return
		}
		if b, ok := objects[name]; ok && r.Method == "GET" {
			http.ServeContent(w, r, "item", time.Time{}, bytes.NewReader(b))
			return
		}
		t.Errorf("unexpected S3 request %s %s", r.Method, name)
		w.WriteHeader(404)
	}))
	defer endpoint.Close()
	require.NoError(t, os.MkdirAll(schema.TmpFileDir, 0700))
	for range 2 {
		store, err := NewS3Store("test", "test", "us-east-1", "legacy", endpoint.URL)
		require.NoError(t, err)
		tags, file, _, err := getArTxOrItemData(item.Id, store)
		require.NoError(t, err)
		require.NotNil(t, file)
		got, err := io.ReadAll(file)
		file.Close()
		os.Remove(file.Name())
		require.NoError(t, err)
		require.Equal(t, payload, got)
		require.Equal(t, "text/plain", getTagValue(tags, "Content-Type"))
		require.NoError(t, store.Close())
	}
}
