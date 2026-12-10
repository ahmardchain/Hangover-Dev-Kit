// Package casebook reads the on-chain community casebook realm
// (onchain/r/casebook) with read-only vm/qeval queries.
package casebook

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/internal/diag"
)

// DefaultPath is where the casebook realm is deployed on Onyx.
const DefaultPath = "gno.land/r/g1ktg9s3a0ervy5aza672w6xxksscpp39mdxzgzr/casebook"

// Entry is the JSON the realm's Lookup returns.
type Entry struct {
	ID          int    `json:"id"`
	Signature   string `json:"signature"`
	Explanation string `json:"explanation"`
	Fix         string `json:"fix"`
	Votes       int    `json:"votes"`
	Author      string `json:"author"`
}

// Reader returns a diag.CasebookReader backed by the realm at path.
func Reader(c *chain.Client, path string) diag.CasebookReader {
	return func(ctx context.Context, signature string) (*diag.CaseEntry, error) {
		e, proof, err := Lookup(ctx, c, path, signature)
		if err != nil || e == nil {
			return nil, err
		}
		return &diag.CaseEntry{ID: e.ID, Signature: e.Signature, Explanation: e.Explanation, Fix: e.Fix,
			Votes: e.Votes, Author: e.Author, Realm: path, Proof: &proof}, nil
	}
}

// Lookup asks the realm for the best entry for a signature. It tries the exact
// signature, then its prefixes (class|realm, class), most specific first.
func Lookup(ctx context.Context, c *chain.Client, path, signature string) (*Entry, chain.Proof, error) {
	var lastProof chain.Proof
	for _, sig := range candidates(signature) {
		raw, proof, err := c.Eval(ctx, path, fmt.Sprintf("Lookup(%s)", strconv.Quote(sig)))
		lastProof = proof
		if err != nil {
			return nil, proof, err
		}
		s, err := UnquoteEval(raw)
		if err != nil {
			return nil, proof, err
		}
		if s == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(s), &e); err != nil {
			return nil, proof, fmt.Errorf("casebook: %w", err)
		}
		return &e, proof, nil
	}
	return nil, lastProof, nil
}

func candidates(sig string) []string {
	out := []string{sig}
	parts := strings.Split(sig, "|")
	// Never fall back to a bare class or, for whyfail, to another function
	// of the same realm: those entries would describe a different failure.
	min := 2
	if parts[0] == "whyfail" {
		min = 3
	}
	for i := len(parts) - 1; i >= min; i-- {
		out = append(out, strings.Join(parts[:i], "|"))
	}
	return out
}

// UnquoteEval turns a qeval result like `("text" string)` into text.
func UnquoteEval(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "(") || !strings.HasSuffix(raw, " string)") {
		return "", fmt.Errorf("casebook: unexpected qeval result %q", truncate(raw, 80))
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(raw, "("), " string)")
	return strconv.Unquote(inner)
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
