package arseeding

import (
	"encoding/json"
	"math"
	"os"
	"path"
	"strings"
	"time"

	"github.com/everFinance/arseeding/schema"
	"github.com/everFinance/goar/types"
	"gorm.io/driver/mysql"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	sqliteName = "seed.sqlite"
)

type Wdb struct {
	Db         *gorm.DB
	legacyKeys bool
}

func NewMysqlDb(dsn string) *Wdb {
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger:          logger.Default.LogMode(logger.Silent),
		CreateBatchSize: 200,
	})
	if err != nil {
		panic(err)
	}
	log.Info("connect mysql db success")
	return &Wdb{Db: db}
}

func NewSqliteDb(dbDir string) *Wdb {
	if err := os.MkdirAll(dbDir, os.ModePerm); err != nil {
		panic(err)
	}
	db, err := gorm.Open(sqlite.Open(path.Join(dbDir, sqliteName)), &gorm.Config{
		Logger:          logger.Default.LogMode(logger.Silent),
		CreateBatchSize: 200,
	})
	if err != nil {
		panic(err)
	}
	log.Info("connect sqlite db success")
	return &Wdb{Db: db}

}

// when use sqlite,same index name in different table will lead to migrate failed,

func (w *Wdb) Migrate(enableManifest bool) error {
	w.legacyKeys = w.Db.Migrator().HasTable("api_keys")
	err := w.Db.AutoMigrate(&schema.Order{}, &schema.OnChainTx{}, &schema.OrderStatistic{})
	if err != nil {
		return err
	}
	if enableManifest {
		err = w.Db.AutoMigrate(&schema.Manifest{})
	}
	return err
}

func (w *Wdb) InsertOrder(order schema.Order) error {
	return w.Db.Create(&order).Error
}

// Orders created before the sort column existed belong to the regular queue.
func (w *Wdb) GetNeedOnChainOrders() ([]schema.Order, error) {
	res := make([]schema.Order, 0)
	err := w.Db.Model(&schema.Order{}).Where("payment_status = ?  and on_chain_status = ? and (sort = ? or sort is null)", schema.SuccPayment, schema.WaitOnChain, false).Limit(2000).Find(&res).Error
	return res, err
}

func (w *Wdb) GetNeedOnChainOrdersSorted() ([]schema.Order, error) {
	res := make([]schema.Order, 0)
	err := w.Db.Model(&schema.Order{}).Where("payment_status = ?  and on_chain_status = ? and sort = ?", schema.SuccPayment, schema.WaitOnChain, true).Limit(2000).Find(&res).Error
	return res, err
}

func (w *Wdb) UpdateOrdOnChainStatus(itemId, status string, tx *gorm.DB) error {
	db := w.Db
	if tx != nil {
		db = tx
	}
	return db.Model(&schema.Order{}).Where("item_id = ?", itemId).Update("on_chain_status", status).Error
}

func (w *Wdb) GetOrdersBySigner(signer string, cursorId int64, num int) ([]schema.Order, error) {
	if cursorId <= 0 {
		cursorId = math.MaxInt64
	}
	records := make([]schema.Order, 0, num)
	err := w.Db.Model(&schema.Order{}).Where("id < ? and signer = ? and on_chain_status != ?", cursorId, signer, schema.FailedOnChain).Order("id DESC").Limit(num).Find(&records).Error
	return records, err
}

func (w *Wdb) GetOrdersByApiKey(apiKey string, cursorId int64, pageSize int, sort string) ([]schema.Order, error) {
	records := make([]schema.Order, 0, pageSize)
	var err error
	query := w.Db.Model(&schema.Order{}).Where(w.keyColumn("api_key")+" IN ?", []string{apiKey, uploadKeyID(apiKey)})
	if strings.ToUpper(sort) == "ASC" {
		if cursorId <= 0 {
			cursorId = 0
		}
		err = query.Where("id > ?", cursorId).Order("id ASC").Limit(pageSize).Find(&records).Error
	} else {
		if cursorId <= 0 {
			cursorId = math.MaxInt64
		}
		err = query.Where("id < ?", cursorId).Order("id DESC").Limit(pageSize).Find(&records).Error
	}
	return records, err
}

func (w *Wdb) ExistProcessedOrderItem(itemId string) (res schema.Order, exist bool) {
	err := w.Db.Model(&schema.Order{}).Where("item_id = ? and (on_chain_status = ? or on_chain_status = ?)", itemId, schema.PendingOnChain, schema.SuccOnChain).First(&res).Error
	if err == nil {
		exist = true
	}
	return
}

func (w *Wdb) InsertArTx(tx schema.OnChainTx) error {
	return w.Db.Create(&tx).Error
}

func (w *Wdb) GetArTxByStatus(status string) ([]schema.OnChainTx, error) {
	res := make([]schema.OnChainTx, 0, 10)
	err := w.Db.Model(schema.OnChainTx{}).Where("status = ?", status).Find(&res).Error
	return res, err
}

func (w *Wdb) UpdateArTxStatus(arId, status string, arTxStatus *types.TxStatus, tx *gorm.DB) error {
	db := w.Db
	if tx != nil {
		db = tx
	}
	data := make(map[string]interface{})
	data["status"] = status
	if arTxStatus != nil {
		data["block_id"] = arTxStatus.BlockIndepHash
		data["block_height"] = arTxStatus.BlockHeight
	}
	return db.Model(&schema.OnChainTx{}).Where("ar_id = ?", arId).Updates(data).Error
}

func (w *Wdb) UpdateArTx(id uint, arId string, curHeight int64, dataSize, reward string, status string) error {
	data := make(map[string]interface{})
	data["ar_id"] = arId
	data["cur_height"] = curHeight
	data["data_size"] = dataSize
	data["reward"] = reward
	data["status"] = status
	return w.Db.Model(&schema.OnChainTx{}).Where("id = ?", id).Updates(data).Error
}

func (w *Wdb) GetKafkaOnChains() ([]schema.OnChainTx, error) {
	results := make([]schema.OnChainTx, 0)
	err := w.Db.Model(&schema.OnChainTx{}).Where("block_height > ? and kafka = ? and status = ?", 1188855, false, schema.SuccOnChain).Limit(10).Find(&results).Error
	return results, err
}

func (w *Wdb) KafkaOnChainDone(id uint) error {
	return w.Db.Model(&schema.OnChainTx{}).Where("id = ?", id).Update("kafka", true).Error
}

func (w *Wdb) InsertManifest(mf schema.Manifest) error {
	return w.Db.Create(&mf).Error
}

func (w *Wdb) GetManifestId(mfUrl string) (string, error) {
	res := schema.Manifest{}
	err := w.Db.Model(&schema.Manifest{}).Where("manifest_url = ?", mfUrl).Last(&res).Error
	return res.ManifestId, err
}

func (w *Wdb) DelManifest(id string) error {
	return w.Db.Where("manifest_id = ?", id).Delete(&schema.Manifest{}).Error
}

func (w *Wdb) GetOrderRealTimeStatistic() ([]byte, error) {
	var results []schema.Result
	status := []string{"waiting", "pending", "success", "failed"}
	w.Db.Model(&schema.Order{}).Select("on_chain_status as status ,count(1) as totals,sum(size) as total_data_size").Group("on_chain_status").Find(&results)

	for _, s := range status {
		flag := true
		for i := range results {
			if s == results[i].Status {
				flag = false
			}
		}
		if flag {
			results = append(results, schema.Result{Status: s})
		}
	}
	return json.Marshal(results)
}

func (w *Wdb) GetOrderStatisticByDate(r schema.Range) ([]*schema.DailyStatistic, error) {
	var orderstatistics []schema.OrderStatistic
	start, _ := time.Parse("20060102", r.Start)
	end, _ := time.Parse("20060102", r.End)
	err := w.Db.Model(&schema.OrderStatistic{}).Where("date >= ? and date <= ?", start, end).Order("date").Find(&orderstatistics).Error
	if err != nil {
		return nil, err
	}
	res := make([]*schema.DailyStatistic, 0)
	for i := range orderstatistics {
		date := orderstatistics[i].Date.Format("20060102")
		res = append(res, &schema.DailyStatistic{
			Date: date,
			Result: schema.Result{
				Status:        schema.SuccOnChain,
				Totals:        orderstatistics[i].Totals,
				TotalDataSize: orderstatistics[i].TotalDataSize,
			},
		})
	}
	return res, nil
}

func (w *Wdb) GetDailyStatisticByDate(r schema.TimeRange) ([]schema.Result, error) {
	var results []schema.Result
	return results, w.Db.Model(&schema.Order{}).Select("count(1) as totals,sum(size) as total_data_size").Where("updated_at >= ? and updated_at < ? and on_chain_status = ?", r.Start, r.End, "success").Group("on_chain_status").Find(&results).Error
}

func (w *Wdb) WhetherExec(r schema.TimeRange) bool {
	var osc schema.OrderStatistic
	err2 := w.Db.Model(&schema.OrderStatistic{}).Where("date >= ? and date < ?", r.Start, r.End).First(&osc).Error
	return err2 != nil
}

func (w *Wdb) GetKafkaOrderInfos() ([]schema.KafkaOrderInfo, error) {
	results := make([]schema.KafkaOrderInfo, 0)
	err := w.Db.Model(&schema.Order{}).Where("expected_block > ? and payment_status = ? and kafka = ?", 1189450, schema.SuccPayment, false).Limit(50).Find(&results).Error
	return results, err
}

func (w *Wdb) KafkaDone(id uint) error {
	return w.Db.Model(&schema.Order{}).Where("id = ?", id).Update("kafka", true).Error
}
