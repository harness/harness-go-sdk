package nextgen_test

import (
	"encoding/json"
	"testing"

	"github.com/harness/harness-go-sdk/harness/nextgen"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CDS-137346: the ServiceNow connector accepts the JWTBearer auth type. The
// serializer has no default case for unknown types (it panics), so the type
// must round-trip through both directions.
func TestServiceNowJWTBearerAuthentication_RoundTrip(t *testing.T) {
	auth := &nextgen.ServiceNowAuthentication{
		Type_: nextgen.ServiceNowAuthTypes.ServiceNowJWTBearer,
		ServiceNowJWTBearer: &nextgen.ServiceNowJWTBearer{
			ClientIdRef:      "account.snow_client_id",
			ClientSecretRef:  "account.snow_client_secret",
			PrivateKeyRef:    "account.snow_private_key",
			Issuer:           "my-client-id",
			Subject:          "harness-integration@example.com",
			KeyId:            "7b97bc2ad5bb4a34a148e5b839ecef7c",
			SigningAlgorithm: "RS256",
		},
	}

	data, err := json.Marshal(auth)
	require.NoError(t, err)

	var out nextgen.ServiceNowAuthentication
	require.NoError(t, json.Unmarshal(data, &out))

	assert.Equal(t, nextgen.ServiceNowAuthTypes.ServiceNowJWTBearer, out.Type_)
	assert.Equal(t, auth.ServiceNowJWTBearer, out.ServiceNowJWTBearer)
	assert.Nil(t, out.ServiceNowAdfs)
	assert.Nil(t, out.ServiceNowRefreshToken)
	assert.Nil(t, out.ServiceNowUserNamePassword)
}

func TestServiceNowJWTBearerAuthentication_WireFormat(t *testing.T) {
	auth := &nextgen.ServiceNowAuthentication{
		Type_: nextgen.ServiceNowAuthTypes.ServiceNowJWTBearer,
		ServiceNowJWTBearer: &nextgen.ServiceNowJWTBearer{
			ClientIdRef:     "account.id",
			ClientSecretRef: "account.secret",
			PrivateKeyRef:   "account.key",
			Issuer:          "iss",
			Subject:         "sub",
		},
	}

	data, err := json.Marshal(auth)
	require.NoError(t, err)

	var wire struct {
		Type string                 `json:"type"`
		Spec map[string]interface{} `json:"spec"`
	}
	require.NoError(t, json.Unmarshal(data, &wire))

	assert.Equal(t, "JWTBearer", wire.Type)
	assert.Equal(t, "account.id", wire.Spec["clientIdRef"])
	assert.Equal(t, "account.secret", wire.Spec["clientSecretRef"])
	assert.Equal(t, "account.key", wire.Spec["privateKeyRef"])
	assert.Equal(t, "iss", wire.Spec["issuer"])
	assert.Equal(t, "sub", wire.Spec["subject"])
	// Optional fields must be omitted, not sent as empty strings: the
	// connector sends the JWT "kid" header only when keyId is set.
	assert.NotContains(t, wire.Spec, "keyId")
	assert.NotContains(t, wire.Spec, "signingAlgorithm")
}

func TestServiceNowAuthTypeValues_IncludesJWTBearer(t *testing.T) {
	assert.Contains(t, nextgen.ServiceNowAuthTypeValues, "JWTBearer")
}
