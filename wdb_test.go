package arseeding

import (
	"testing"

	"github.com/everFinance/arseeding/schema"
	"github.com/stretchr/testify/require"
)

func TestLegacyQueue(t *testing.T) {
	w := NewSqliteDb(t.TempDir())
	db, err := w.Db.DB()
	require.NoError(t, err)
	defer db.Close()
	require.NoError(t, w.Db.Exec("CREATE TABLE orders (id integer primary key, item_id text, payment_status text, on_chain_status text, api_key text)").Error)
	require.NoError(t, w.Db.Exec("INSERT INTO orders VALUES (1,'waiting','paid','waiting','old'),(2,'unpaid','unpaid','waiting','old'),(3,'done','paid','success','old'),(4,'pending','paid','pending','old')").Error)
	require.NoError(t, w.Db.Exec("CREATE TABLE token_prices (symbol text)").Error)
	require.NoError(t, w.Db.Exec("INSERT INTO token_prices VALUES ('AR')").Error)
	for range 2 {
		require.NoError(t, w.Migrate(false))
		require.False(t, w.Db.Migrator().HasIndex(&schema.Order{}, "idx5"))
		orders, err := w.GetNeedOnChainOrders()
		require.NoError(t, err)
		require.Len(t, orders, 1)
		require.Equal(t, "waiting", orders[0].ItemId)
		require.Equal(t, "old", orders[0].ApiKey)
		var symbol string
		require.NoError(t, w.Db.Raw("SELECT symbol FROM token_prices").Scan(&symbol).Error)
		require.Equal(t, "AR", symbol)
		require.False(t, w.Db.Migrator().HasTable("auto_api_keys"))
	}
	require.NoError(t, w.InsertOrder(schema.Order{ItemId: "seq", PaymentStatus: schema.SuccPayment, OnChainStatus: schema.WaitOnChain, Sort: true}))
	sorted, err := w.GetNeedOnChainOrdersSorted()
	require.NoError(t, err)
	require.Len(t, sorted, 1)
	require.Equal(t, "seq", sorted[0].ItemId)
}
