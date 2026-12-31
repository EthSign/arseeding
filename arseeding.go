package arseeding

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/everFinance/arseeding/cache"
	"github.com/everFinance/arseeding/config"
	"github.com/everFinance/arseeding/rawdb"
	"github.com/everFinance/arseeding/schema"
	"github.com/everFinance/arseeding/sdk"
	"github.com/everFinance/goar"
	"github.com/everFinance/goar/types"
	"github.com/gin-gonic/gin"
	"github.com/go-co-op/gocron"
)

var log = slog.With("component", "arseeding")

type Arseeding struct {
	store           *Store
	engine          *gin.Engine
	submitLocker    sync.Mutex
	endOffsetLocker sync.Mutex

	arCli     *goar.Client
	taskMg    *TaskManager
	scheduler *gocron.Scheduler
	arnsCli   *ArNs

	cache    *Cache
	config   *config.Config
	KWriters map[string]*KWriter // key: topic

	// ANS-104 bundle
	arseedCli         *sdk.ArSeedCli
	wdb               *Wdb
	bundler           *goar.Wallet
	bundlerItemSigner *goar.ItemSigner
	EnableManifest    bool
	uploadKey         string
	arNode            string
	discoverPeers     bool
	expectedRange     int64 // default 50 block
	customTags        []types.Tag
	localCache        *cache.Cache
}

func loadBundlerWallet(keyPath, keyJSON, arNode string) (*goar.Wallet, error) {
	keyJSON = strings.TrimSpace(keyJSON)
	if keyJSON == "" {
		return goar.NewWalletFromPath(keyPath, arNode)
	}

	wallet, err := goar.NewWallet([]byte(keyJSON), arNode)
	if err != nil {
		// The JWK parser can include input values in its errors.
		return nil, errors.New("invalid KEY_JSON: expected an Arweave private JWK")
	}
	return wallet, nil
}

func New(
	boltDirPath, mySqlDsn string, sqliteDir string, useSqlite bool,
	arWalletKeyPath, arWalletKeyJSON string, arNode, cuUrl, uploadKey string, enableManifest, discoverPeers bool,
	useS3 bool, s3AccKey, s3SecretKey, s3BucketPrefix, s3Region, s3Endpoint string,
	use4EVER bool, useAliyun bool, aliyunEndpoint, aliyunAccKey, aliyunSecretKey, aliyunPrefix string,
	useMongoDb bool, mongodbUri string,
	port string, customTags []types.Tag, useKafka bool, kafkaUri string,
) *Arseeding {
	bundler, err := loadBundlerWallet(arWalletKeyPath, arWalletKeyJSON, arNode)
	if err != nil {
		panic(err)
	}
	KVDb := &Store{}

	switch {
	case useS3 && useAliyun:
		panic("can not use both s3 and aliyun")
	case useS3:
		if use4EVER {
			s3Endpoint = rawdb.ForeverLandEndpoint // inject 4everland endpoint
		}
		KVDb, err = NewS3Store(s3AccKey, s3SecretKey, s3Region, s3BucketPrefix, s3Endpoint)
	case useAliyun:
		KVDb, err = NewAliyunStore(aliyunEndpoint, aliyunAccKey, aliyunSecretKey, aliyunPrefix)
	case useMongoDb:
		KVDb, err = NewMongoDBStore(context.Background(), mongodbUri)
	default:
		KVDb, err = NewBoltStore(boltDirPath)
	}

	if err != nil {
		panic(err)
	}

	jobmg := NewTaskMg()
	if err := jobmg.InitTaskMg(KVDb); err != nil {
		panic(err)
	}
	wdb := &Wdb{}
	if useSqlite {
		wdb = NewSqliteDb(sqliteDir)
	} else {
		wdb = NewMysqlDb(mySqlDsn)
	}
	if err = wdb.Migrate(enableManifest); err != nil {
		panic(err)
	}
	itemSigner, err := goar.NewItemSigner(bundler.Signer)
	if err != nil {
		panic(err)
	}

	localArseedUrl := "http://127.0.0.1" + port
	a := &Arseeding{
		config:            config.New(mySqlDsn, sqliteDir, useSqlite),
		store:             KVDb,
		engine:            gin.Default(),
		submitLocker:      sync.Mutex{},
		endOffsetLocker:   sync.Mutex{},
		arCli:             goar.NewClient(arNode),
		taskMg:            jobmg,
		scheduler:         gocron.NewScheduler(time.UTC),
		arseedCli:         sdk.New(localArseedUrl),
		wdb:               wdb,
		bundler:           bundler,
		bundlerItemSigner: itemSigner,
		EnableManifest:    enableManifest,
		uploadKey:         strings.TrimSpace(uploadKey),
		arNode:            arNode,
		discoverPeers:     discoverPeers,
		expectedRange:     schema.DefaultExpectedRange,
		customTags:        customTags,
	}

	if enableManifest && cuUrl != "" {
		a.arnsCli = NewArNs(cuUrl, "")
	}

	// init cache
	var peerMap map[string]int64
	if discoverPeers {
		peerMap, _ = KVDb.LoadPeers()
	}
	if peerMap == nil {
		peerMap = make(map[string]int64)
	}
	a.cache = NewCache(a.arCli, peerMap)
	if err := os.MkdirAll(schema.TmpFileDir, os.ModePerm); err != nil {
		panic(err)
	}

	if useKafka {
		kwriters, err := NewKWriters(kafkaUri)
		if err != nil {
			log.Error("NewKWriters(kafkaUri)", "err", err)
			panic(err)
		}
		a.KWriters = kwriters
	}

	if a.arnsCli != nil {
		localCache, err := cache.NewLocalCache(60 * time.Minute)
		if err != nil {
			log.Error("NewLocalCache", "err", err)
		}
		a.localCache = localCache
	}
	return a
}

func (s *Arseeding) Run(port string, bundleInterval int) {
	s.config.Run()
	go s.runAPI(port)
	go s.runJobs(bundleInterval)
	go s.runTask()
}

func (s *Arseeding) Close() {
	s.store.Close()
	for _, k := range s.KWriters {
		k.Close()
	}
	log.Warn("arseeding closed")
}
