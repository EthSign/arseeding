package arseeding

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArNsDryRun(t *testing.T) {
	cu := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/dry-run", r.URL.Path)
		assert.Equal(t, ArNsPid, r.URL.Query().Get("process-id"))
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"Messages":[{"Data":"{\"processId\":\"example-process\"}"}]}`))
	}))
	defer cu.Close()

	record, err := NewArNs(cu.URL, "").GetRootDomainRecord("example")
	require.NoError(t, err)
	require.Equal(t, "example-process", record.ProcessId)
}

func TestArNs(t *testing.T) {
	cuUrl := "https://cu.ar-io.dev"
	muUrl := ""
	arns := NewArNs(cuUrl, muUrl)

	domain := "permaswap"
	record, err := arns.GetRootDomainRecord(domain)
	assert.NoError(t, err)
	t.Log(*record)

	state, err := arns.GetDomainProcessState(record.ProcessId)
	assert.NoError(t, err)
	t.Log(*state)
}

func TestArNs_GetDomainRecord(t *testing.T) {
	cuUrl := "https://cu.ar-io.dev"
	muUrl := ""
	arns := NewArNs(cuUrl, muUrl)

	domain := "ao"
	txId, err := arns.QueryDomainTxId(domain)
	assert.NoError(t, err)
	t.Log(txId)
}
