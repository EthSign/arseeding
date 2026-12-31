package arseeding

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBase64Address(t *testing.T) {
	pub := "BNGYKP0o-HlwclXUOzKSAXuSE1RPLfhLvo3_d9JuQNGrbg4z1UA_AAD8REXBAFjjN5GJt85vk2KvYdwwER812ro"
	addr, err := Base64Address(pub)
	assert.NoError(t, err)
	assert.Equal(t, "NqG1FwGUVRcOzZeVHciV6pFLRgS1l4AkbxaYXY0kxvM", addr)
}
