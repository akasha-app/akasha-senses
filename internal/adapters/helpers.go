package adapters

import (
	"crypto/sha256"
	"encoding/hex"

	"github.com/akasha-app/akasha-senses/internal/policy"
)

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

var policyPaths = policy.Paths
var relativePolicyPaths = policy.RelativePaths
