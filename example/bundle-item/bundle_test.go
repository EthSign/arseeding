package bundle_item

import (
	"github.com/everFinance/arseeding/schema"
	"github.com/everFinance/arseeding/sdk"
)

// Pass in a secret loaded by the application at startup.
func uploadJSON(baseURL, apiKey string, body []byte) (*schema.RespItemId, error) {
	return sdk.New(baseURL).SubmitNativeData(apiKey, body, "application/json", nil)
}
