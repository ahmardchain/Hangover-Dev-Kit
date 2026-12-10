// Package chain reads what Hangover needs from a gno.land network: failed
// transactions from the tx-indexer, and params, accounts, package metadata and
// source files from the RPC node's abci_query endpoint.
//
// Every read also produces a Proof: the exact curl command a reader can run to
// see the same fact for themselves. See docs/VERIFIED.md for where each path
// was checked.
package chain

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Network describes one gno.land network.
type Network struct {
	Name    string `json:"name"`
	ChainID string `json:"chain_id"`
	RPC     string `json:"rpc"`     // https://host (no trailing slash)
	Indexer string `json:"indexer"` // GraphQL endpoint
	Gnoweb  string `json:"gnoweb"`
	// GnokeyRemote is what to pass to gnokey -remote.
	GnokeyRemote string `json:"gnokey_remote"`
	// Version is the gno release the network runs, from the network's
	// UPGRADES.md (it is not exposed by the node itself).
	Version string `json:"version"`
	Faucet  string `json:"faucet,omitempty"`
}

// Onyx is the current gno.land testnet. Values verified in docs/VERIFIED.md.
var Onyx = Network{
	Name:         "onyx",
	ChainID:      "onyx-1",
	RPC:          "https://rpc.onyx.testnets.gno.land",
	Indexer:      "https://indexer.onyx.testnets.gno.land/graphql/query",
	Gnoweb:       "https://onyx.testnets.gno.land",
	GnokeyRemote: "https://rpc.onyx.testnets.gno.land:443",
	Version:      "v1.8.1-rc.1",
	Faucet:       "https://faucet.gno.land",
}

// Proof is a reproducible command showing one fact.
type Proof struct {
	What string `json:"what"`
	Curl string `json:"curl"`
}

// Client talks to one network.
type Client struct {
	Net  Network
	HTTP *http.Client
	// RPCOverride, when set, is used instead of Net.RPC for requests (proofs
	// still show Net.RPC). Lets tests and sandboxes point at a relay.
	RPCOverride string
}

func New(n Network) *Client {
	return &Client{Net: n, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

func (c *Client) rpcBase() string {
	if c.RPCOverride != "" {
		return strings.TrimRight(c.RPCOverride, "/")
	}
	return c.Net.RPC
}

// ---- tx-indexer ----

// Coin is an amount in one denom.
type Coin struct {
	Amount int64  `json:"amount"`
	Denom  string `json:"denom"`
}

func (c Coin) String() string { return strconv.FormatInt(c.Amount, 10) + c.Denom }

// File is one source file of a package in an addpkg message.
type File struct {
	Name string `json:"name"`
	Body string `json:"body"`
}

// Msg is the subset of a transaction message Hangover reads.
type Msg struct {
	Type       string   `json:"type"` // MsgAddPackage, MsgCall, MsgRun, BankMsgSend, MsgEnablePackage, ...
	Caller     string   `json:"caller,omitempty"`
	PkgPath    string   `json:"pkg_path,omitempty"`
	PkgName    string   `json:"pkg_name,omitempty"`
	Func       string   `json:"func,omitempty"`
	Args       []string `json:"args,omitempty"`
	Send       string   `json:"send,omitempty"`
	MaxDeposit string   `json:"max_deposit,omitempty"`
	Files      []File   `json:"files,omitempty"`
}

// Tx is a transaction as the indexer reports it.
type Tx struct {
	Hash        string `json:"hash"`
	BlockHeight int64  `json:"block_height"`
	Success     bool   `json:"success"`
	GasWanted   int64  `json:"gas_wanted"`
	GasUsed     int64  `json:"gas_used"`
	GasFee      Coin   `json:"gas_fee"`
	Messages    []Msg  `json:"messages"`
	Error       string `json:"error"`
	Log         string `json:"log"`
}

const txFields = `hash block_height success gas_wanted gas_used gas_fee { amount denom }
 messages { value { __typename
  ... on MsgAddPackage { creator max_deposit send package { path name files { name body } } }
  ... on MsgCall { caller pkg_path func args send max_deposit }
  ... on MsgRun { caller send max_deposit package { path name } }
  ... on BankMsgSend { from_address to_address amount }
 } }
 response { log error }`

type gqlTx struct {
	Hash        string `json:"hash"`
	BlockHeight int64  `json:"block_height"`
	Success     bool   `json:"success"`
	GasWanted   int64  `json:"gas_wanted"`
	GasUsed     int64  `json:"gas_used"`
	GasFee      *Coin  `json:"gas_fee"`
	Messages    []struct {
		Value struct {
			Typename    string   `json:"__typename"`
			Creator     string   `json:"creator"`
			Caller      string   `json:"caller"`
			FromAddress string   `json:"from_address"`
			PkgPath     string   `json:"pkg_path"`
			Func        string   `json:"func"`
			Args        []string `json:"args"`
			Send        string   `json:"send"`
			Amount      string   `json:"amount"`
			MaxDeposit  string   `json:"max_deposit"`
			Package     *struct {
				Path  string `json:"path"`
				Name  string `json:"name"`
				Files []File `json:"files"`
			} `json:"package"`
		} `json:"value"`
	} `json:"messages"`
	Response struct {
		Log   string `json:"log"`
		Error string `json:"error"`
	} `json:"response"`
}

func (g gqlTx) toTx() Tx {
	t := Tx{Hash: g.Hash, BlockHeight: g.BlockHeight, Success: g.Success,
		GasWanted: g.GasWanted, GasUsed: g.GasUsed, Error: g.Response.Error, Log: g.Response.Log}
	if g.GasFee != nil {
		t.GasFee = *g.GasFee
	}
	for _, m := range g.Messages {
		v := m.Value
		msg := Msg{Type: v.Typename, Func: v.Func, Args: v.Args, Send: v.Send, MaxDeposit: v.MaxDeposit, PkgPath: v.PkgPath}
		switch {
		case v.Creator != "":
			msg.Caller = v.Creator
		case v.Caller != "":
			msg.Caller = v.Caller
		case v.FromAddress != "":
			msg.Caller = v.FromAddress
			msg.Send = v.Amount
		}
		if v.Package != nil {
			if msg.PkgPath == "" {
				msg.PkgPath = v.Package.Path
			}
			msg.PkgName = v.Package.Name
			msg.Files = v.Package.Files
		}
		t.Messages = append(t.Messages, msg)
	}
	return t
}

// GraphQL runs a query against the indexer.
func (c *Client) GraphQL(ctx context.Context, query string, out any) error {
	if c.Net.Indexer == "" {
		return fmt.Errorf("no tx indexer known for %s", c.Net.ChainID)
	}
	body, _ := json.Marshal(map[string]string{"query": query})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Net.Indexer, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("indexer: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("indexer: HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))
	}
	var env struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("indexer: %w", err)
	}
	if len(env.Errors) > 0 {
		return fmt.Errorf("indexer: %s", env.Errors[0].Message)
	}
	return json.Unmarshal(env.Data, out)
}

// GraphQLProof renders a curl for an indexer query.
func (c *Client) GraphQLProof(what, query string) Proof {
	body, _ := json.Marshal(map[string]string{"query": compactSpaces(query)})
	return Proof{What: what, Curl: fmt.Sprintf("curl -s %s -H 'content-type: application/json' -d %s", c.Net.Indexer, shellQuote(string(body)))}
}

// ErrNotFound is returned when the indexer has no tx with that hash.
var ErrNotFound = errors.New("not found")

// TxByHash fetches one transaction. The public Onyx RPC runs with tx_index
// "off", so the indexer is the only place to look a tx up by hash.
func (c *Client) TxByHash(ctx context.Context, hash string) (Tx, Proof, error) {
	hash = NormalizeHash(hash)
	q := fmt.Sprintf(`{ getTransactions(where:{hash:{eq:%q}}) { %s } }`, hash, txFields)
	proof := c.GraphQLProof("the transaction, its messages and the node's error log", fmt.Sprintf(`{ getTransactions(where:{hash:{eq:%q}}) { hash block_height success gas_wanted gas_used gas_fee { amount denom } response { log error } } }`, hash))
	var out struct {
		Txs []gqlTx `json:"getTransactions"`
	}
	if err := c.GraphQL(ctx, q, &out); err != nil {
		return Tx{}, proof, err
	}
	if len(out.Txs) == 0 {
		return Tx{}, proof, ErrNotFound
	}
	return out.Txs[0].toTx(), proof, nil
}

// TxFields is the indexer field selection Hangover uses for a transaction.
func TxFields() string { return strings.Join(strings.Fields(txFields), " ") }

// TxQuery is the indexer query TxByHash runs, for snapshots and proofs.
func TxQuery(hash string) string {
	return fmt.Sprintf(`{ getTransactions(where:{hash:{eq:%q}}) { %s } }`, NormalizeHash(hash), txFields)
}

// ParseTxSnapshot decodes a saved indexer response ({"data":{"getTransactions":[...]}}).
func ParseTxSnapshot(raw []byte) (Tx, error) {
	var out struct {
		Data struct {
			Txs []gqlTx `json:"getTransactions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return Tx{}, err
	}
	if len(out.Data.Txs) == 0 {
		return Tx{}, ErrNotFound
	}
	return out.Data.Txs[0].toTx(), nil
}

// ParseTxSnapshots decodes a saved indexer response holding many txs.
func ParseTxSnapshots(raw []byte) ([]Tx, error) {
	var out struct {
		Data struct {
			Txs []gqlTx `json:"getTransactions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	txs := make([]Tx, len(out.Data.Txs))
	for i, g := range out.Data.Txs {
		txs[i] = g.toTx()
	}
	return txs, nil
}

// TxsAtHeight returns every tx in a block.
func (c *Client) TxsAtHeight(ctx context.Context, height int64) ([]Tx, Proof, error) {
	q := fmt.Sprintf(`{ getTransactions(where:{block_height:{eq:%d}}) { %s } }`, height, txFields)
	proof := c.GraphQLProof(fmt.Sprintf("the transactions in block %d", height), fmt.Sprintf(`{ getTransactions(where:{block_height:{eq:%d}}) { hash success messages { value { __typename ... on MsgAddPackage { package { path files { name } } } } } } }`, height))
	var out struct {
		Txs []gqlTx `json:"getTransactions"`
	}
	if err := c.GraphQL(ctx, q, &out); err != nil {
		return nil, proof, err
	}
	txs := make([]Tx, 0, len(out.Txs))
	for _, g := range out.Txs {
		txs = append(txs, g.toTx())
	}
	return txs, proof, nil
}

// NormalizeHash accepts a tx hash as base64 (what gnokey prints), base64url,
// or hex, and returns standard base64.
func NormalizeHash(h string) string {
	h = strings.TrimSpace(h)
	if len(h) == 64 {
		if b, err := hex.DecodeString(h); err == nil {
			return base64.StdEncoding.EncodeToString(b)
		}
	}
	h = strings.NewReplacer("-", "+", "_", "/").Replace(h)
	if m := len(h) % 4; m != 0 {
		h += strings.Repeat("=", 4-m)
	}
	return h
}

// ---- abci_query ----

// QueryError is an error the node returned for a query.
type QueryError struct {
	Type string
	Log  string
}

func (e *QueryError) Error() string { return e.Type + ": " + firstTraceLine(e.Log) }

// Query runs abci_query and returns the raw response data.
func (c *Client) Query(ctx context.Context, path, data string) ([]byte, Proof, error) {
	proof := c.QueryProof(path, data)
	u := fmt.Sprintf("%s/abci_query?path=%s&data=0x%s", c.rpcBase(), url.QueryEscape(`"`+path+`"`), hex.EncodeToString([]byte(data)))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, proof, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, proof, fmt.Errorf("rpc: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, proof, err
	}
	var env struct {
		Result *struct {
			Response struct {
				ResponseBase struct {
					Error json.RawMessage `json:"Error"`
					Data  []byte          `json:"Data"`
					Log   string          `json:"Log"`
				} `json:"ResponseBase"`
			} `json:"response"`
		} `json:"result"`
		Error *struct {
			Message string `json:"message"`
			Data    string `json:"data"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, proof, fmt.Errorf("rpc: HTTP %d: %w", resp.StatusCode, err)
	}
	if env.Error != nil {
		return nil, proof, fmt.Errorf("rpc: %s %s", env.Error.Message, env.Error.Data)
	}
	if env.Result == nil {
		return nil, proof, fmt.Errorf("rpc: empty result")
	}
	rb := env.Result.Response.ResponseBase
	if len(rb.Error) > 0 && string(rb.Error) != "null" {
		var t struct {
			Type string `json:"@type"`
		}
		_ = json.Unmarshal(rb.Error, &t)
		return nil, proof, &QueryError{Type: t.Type, Log: rb.Log}
	}
	return rb.Data, proof, nil
}

// QueryProof renders the curl for an abci_query.
func (c *Client) QueryProof(path, data string) Proof {
	u := fmt.Sprintf("%s/abci_query?path=%%22%s%%22", c.Net.RPC, path)
	if data != "" {
		u += "&data=0x" + hex.EncodeToString([]byte(data))
	}
	what := path
	if data != "" {
		what += " " + data
	}
	return Proof{What: what, Curl: fmt.Sprintf("curl -s '%s' | jq -r .result.response.ResponseBase.Data | base64 -d", u)}
}

// GasPrice is the chain's current minimum gas price: Price per Gas units.
type GasPrice struct {
	Gas   int64
	Price Coin
}

func (g GasPrice) String() string { return fmt.Sprintf("%s/%dgas", g.Price, g.Gas) }

// MinFee returns the smallest fee the chain accepts for gasWanted at this
// price: ceil(gasWanted * price / gas). See std.GasPrice.IsGTE.
func (g GasPrice) MinFee(gasWanted int64) int64 {
	if g.Gas <= 0 {
		return 0
	}
	num := gasWanted * g.Price.Amount
	q := num / g.Gas
	if num%g.Gas != 0 {
		q++
	}
	return q
}

// GasPrice reads auth/gasprice.
func (c *Client) GasPrice(ctx context.Context) (GasPrice, Proof, error) {
	data, proof, err := c.Query(ctx, "auth/gasprice", "")
	proof.What = "current minimum gas price (auth/gasprice)"
	if err != nil {
		return GasPrice{}, proof, err
	}
	var v struct {
		Gas   string `json:"gas"`
		Price string `json:"price"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return GasPrice{}, proof, err
	}
	gas, _ := strconv.ParseInt(v.Gas, 10, 64)
	price, err := ParseCoin(v.Price)
	if err != nil {
		return GasPrice{}, proof, err
	}
	return GasPrice{Gas: gas, Price: price}, proof, nil
}

// Param reads one chain param, e.g. "vm:p:storage_price".
func (c *Client) Param(ctx context.Context, key string) (json.RawMessage, Proof, error) {
	data, proof, err := c.Query(ctx, "params/"+key, "")
	proof.What = "chain param " + key
	return data, proof, err
}

// ParamString reads a string param.
func (c *Client) ParamString(ctx context.Context, key string) (string, Proof, error) {
	raw, proof, err := c.Param(ctx, key)
	if err != nil {
		return "", proof, err
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", proof, err
	}
	return s, proof, nil
}

// ParamStrings reads a []string param.
func (c *Client) ParamStrings(ctx context.Context, key string) ([]string, Proof, error) {
	raw, proof, err := c.Param(ctx, key)
	if err != nil {
		return nil, proof, err
	}
	var s []string
	if len(raw) == 0 {
		return nil, proof, nil
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, proof, err
	}
	return s, proof, nil
}

// Account is the subset of auth/accounts Hangover reads.
type Account struct {
	Address       string
	Exists        bool
	AccountNumber uint64
	Sequence      uint64
}

// Account reads auth/accounts/<addr>.
func (c *Client) Account(ctx context.Context, addr string) (Account, Proof, error) {
	data, proof, err := c.Query(ctx, "auth/accounts/"+addr, "")
	proof.What = "account " + addr + " (number and sequence)"
	if err != nil {
		return Account{}, proof, err
	}
	a := Account{Address: addr}
	if len(data) == 0 || string(data) == "null" {
		return a, proof, nil
	}
	var v struct {
		BaseAccount struct {
			AccountNumber string `json:"account_number"`
			Sequence      string `json:"sequence"`
		} `json:"BaseAccount"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return a, proof, err
	}
	a.Exists = true
	a.AccountNumber, _ = strconv.ParseUint(v.BaseAccount.AccountNumber, 10, 64)
	a.Sequence, _ = strconv.ParseUint(v.BaseAccount.Sequence, 10, 64)
	return a, proof, nil
}

// Balance reads bank/balances/<addr> and returns the ugnot amount.
func (c *Client) Balance(ctx context.Context, addr string) (int64, Proof, error) {
	data, proof, err := c.Query(ctx, "bank/balances/"+addr, "")
	proof.What = "balance of " + addr
	if err != nil {
		return 0, proof, err
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return 0, proof, err
	}
	coins, err := ParseCoins(s)
	if err != nil {
		return 0, proof, err
	}
	for _, c := range coins {
		if c.Denom == "ugnot" {
			return c.Amount, proof, nil
		}
	}
	return 0, proof, nil
}

// PkgMeta is vm/qpkgmeta_json.
type PkgMeta struct {
	Path       string `json:"path"`
	Status     string `json:"status"` // live | inert | absent
	Creator    string `json:"creator"`
	Height     int64  `json:"height"`
	MaxDeposit string `json:"max_deposit"`
	Reason     string `json:"reason"`
	Pending    bool   `json:"pending"`
}

// PkgMeta reads the deploy status of a package path.
func (c *Client) PkgMeta(ctx context.Context, path string) (PkgMeta, Proof, error) {
	data, proof, err := c.Query(ctx, "vm/qpkgmeta_json", path)
	proof.What = "deploy status of " + path + " (vm/qpkgmeta_json)"
	if err != nil {
		return PkgMeta{}, proof, err
	}
	var m PkgMeta
	err = json.Unmarshal(data, &m)
	return m, proof, err
}

// File reads one source file of a live package (vm/qfile "<pkgpath>/<file>").
func (c *Client) File(ctx context.Context, pkgPath, file string) (string, Proof, error) {
	data, proof, err := c.Query(ctx, "vm/qfile", pkgPath+"/"+file)
	proof.What = "on-chain source of " + pkgPath + "/" + file
	return string(data), proof, err
}

// Eval runs vm/qeval "<pkgpath>.<expr>" (read-only).
func (c *Client) Eval(ctx context.Context, pkgPath, expr string) (string, Proof, error) {
	data, proof, err := c.Query(ctx, "vm/qeval", pkgPath+"."+expr)
	proof.What = "read-only evaluation of " + pkgPath + "." + expr
	return string(data), proof, err
}

// ---- helpers ----

// ParseCoin parses "100ugnot".
func ParseCoin(s string) (Coin, error) {
	s = strings.TrimSpace(s)
	i := 0
	for i < len(s) && (s[i] >= '0' && s[i] <= '9') {
		i++
	}
	if i == 0 || i == len(s) {
		return Coin{}, fmt.Errorf("invalid coin %q", s)
	}
	n, err := strconv.ParseInt(s[:i], 10, 64)
	if err != nil {
		return Coin{}, err
	}
	return Coin{Amount: n, Denom: s[i:]}, nil
}

// ParseCoins parses "1ugnot,2foo". Empty means none.
func ParseCoins(s string) ([]Coin, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	var out []Coin
	for _, p := range strings.Split(s, ",") {
		c, err := ParseCoin(p)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// UgnotOf returns the ugnot amount in a coins string, 0 if none.
func UgnotOf(s string) int64 {
	cs, _ := ParseCoins(s)
	for _, c := range cs {
		if c.Denom == "ugnot" {
			return c.Amount
		}
	}
	return 0
}

func firstTraceLine(log string) string {
	for _, l := range strings.Split(log, "\n") {
		l = strings.TrimSpace(l)
		if i := strings.Index(l, " - "); i >= 0 && strings.HasPrefix(l, "0 ") {
			return l[i+3:]
		}
	}
	return truncate(log, 200)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func compactSpaces(s string) string { return strings.Join(strings.Fields(s), " ") }

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// NodeChainID asks a node for its chain-id (the "network" field of /status).
// remote is a gnokey -remote value: http(s)://host[:port] or tcp://host:port.
func NodeChainID(ctx context.Context, hc *http.Client, remote string) (string, Proof, error) {
	base := strings.TrimRight(remote, "/")
	if strings.HasPrefix(base, "tcp://") {
		base = "http://" + strings.TrimPrefix(base, "tcp://")
	} else if !strings.Contains(base, "://") {
		base = "http://" + base
	}
	proof := Proof{What: "chain-id of the node at " + remote, Curl: fmt.Sprintf("curl -s %s/status | jq -r .result.node_info.network", base)}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/status", nil)
	if err != nil {
		return "", proof, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", proof, err
	}
	defer resp.Body.Close()
	var st struct {
		Result struct {
			NodeInfo struct {
				Network string `json:"network"`
			} `json:"node_info"`
		} `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&st); err != nil {
		return "", proof, err
	}
	return st.Result.NodeInfo.Network, proof, nil
}
