package arseeding

import (
	"github.com/everFinance/arseeding/schema"
	"github.com/everFinance/goar/types"
	"github.com/everFinance/goar/utils"
	"gorm.io/gorm"
)

func (s *Arseeding) ProcessSubmitItem(item types.BundleItem, apiKey string, isSort bool, size int64) (schema.Order, error) {
	if err := utils.VerifyBundleItem(item); err != nil {
		return schema.Order{}, err
	}
	if item.DataReader != nil { // reset io stream to origin of the file
		if _, err := item.DataReader.Seek(0, 0); err != nil {
			return schema.Order{}, err
		}
	}
	// store item
	if err := s.saveItem(item); err != nil {
		return schema.Order{}, err
	}

	signerAddr, err := utils.ItemSignerAddr(item)
	if err != nil {
		return schema.Order{}, err
	}
	order := schema.Order{
		ItemId:        item.Id,
		Signer:        signerAddr,
		PaymentStatus: schema.SuccPayment,
		SignType:      item.SignatureType,
		Size:          size,
		ExpectedBlock: s.cache.GetInfo().Height + s.expectedRange,
		OnChainStatus: schema.WaitOnChain,
		ApiKey:        uploadKeyID(apiKey),
		Sort:          isSort,
	}

	// insert to mysql
	if err = s.wdb.InsertOrder(order); err != nil {
		return schema.Order{}, err
	}
	return order, nil
}

func (s *Arseeding) ParseAndSaveBundleItems(arId string, data []byte) error {
	if s.store.ExistArIdToItemIds(arId) {
		return nil
	}

	bundle, err := utils.DecodeBundle(data)
	if err != nil {
		return err
	}
	itemIds := make([]string, 0, len(bundle.Items))
	// save items
	for _, item := range bundle.Items {
		if err = s.saveItem(item); err != nil {
			log.Error("s.saveItem(item)", "err", err, "arId", arId)
			return err
		}
		// process manifest
		if s.EnableManifest && getTagValue(item.Tags, schema.ContentType) == schema.ManifestType {
			mfUrl := expectedTxSandbox(item.Id)
			if _, err = s.wdb.GetManifestId(mfUrl); err == gorm.ErrRecordNotFound {
				// insert new record
				if err = s.wdb.InsertManifest(schema.Manifest{
					ManifestUrl: mfUrl,
					ManifestId:  item.Id,
				}); err != nil {
					log.Error("s.wdb.InsertManifest(res)", "err", err, "itemId", item.Id)
					return err
				}
			}
		}
		itemIds = append(itemIds, item.Id)
	}

	// save arId to itemIds
	return s.store.SaveArIdToItemIds(arId, itemIds)
}

func (s *Arseeding) saveItem(item types.BundleItem) error {
	if s.store.IsExistItemBinary(item.Id) {
		return nil
	}
	return s.store.AtomicSaveItem(item)
}

func (s *Arseeding) DelItem(itemId string) error {
	if !s.store.IsExistItemBinary(itemId) {
		return nil
	}

	return s.store.AtomicDelItem(itemId)
}
