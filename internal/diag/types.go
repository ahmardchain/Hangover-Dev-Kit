// Package diag is Hangover's rules engine: it turns a failed gno.land
// transaction, or a failed gnokey run, into a cause, an explanation, a fix and
// (when it applies) a corrected gnokey command.
//
// Labels:
//   - verified: decoded mechanically from the chain's own error text, chain
//     data or a simulation. Each fact carries the query that shows it.
//   - inferred: a heuristic. It carries a confidence level.
package diag

import (
	"github.com/ahmardchain/hangover/internal/chain"
	"github.com/ahmardchain/hangover/kb"
)

// Class is a failure class.
type Class string

const (
	OutOfGas          Class = "out_of_gas"
	InsufficientFee   Class = "insufficient_fee"
	StorageDeposit    Class = "storage_deposit_cap"
	InsufficientFunds Class = "insufficient_funds"
	Namespace         Class = "namespace_unauthorized"
	PkgExists         Class = "package_exists"
	InvalidPath       Class = "invalid_package_path"
	Compile           Class = "compile_error"
	Panic             Class = "realm_panic"
	SigFailure        Class = "signature"
	TxDecode          Class = "tx_decode"
	PkgNotLive        Class = "package_not_live"
	RunRestricted     Class = "run_restricted"
	UnspendableSend   Class = "unspendable_send"
	NotApprover       Class = "not_pkg_approver"
	StaleApproval     Class = "stale_approval"
	BadCall           Class = "bad_call"
	Unknown           Class = "unknown"
	Success           Class = "success"
)

// Classes lists every class with a one-line title, for docs and --list.
var Classes = []struct {
	Class Class
	Title string
}{
	{OutOfGas, "the transaction ran out of gas"},
	{InsufficientFee, "the fee is below the chain's minimum gas price"},
	{StorageDeposit, "the storage deposit needed is above -max-deposit"},
	{InsufficientFunds, "the account cannot pay the fee, deposit or send"},
	{Namespace, "the key may not deploy under that namespace"},
	{PkgExists, "a package already exists at that path"},
	{InvalidPath, "the package path or files are not valid"},
	{Compile, "the package does not type-check"},
	{Panic, "the realm panicked"},
	{SigFailure, "signature verification failed (chain-id, account or sequence)"},
	{TxDecode, "the node could not decode the transaction (client too old)"},
	{PkgNotLive, "the package called is not live (absent, or parked by the inert policy)"},
	{RunRestricted, "MsgRun is restricted to an allowlist on this chain"},
	{UnspendableSend, "coins were sent where nothing can spend them"},
	{NotApprover, "only a package approver may enable packages"},
	{StaleApproval, "the parked package changed after it was approved"},
	{BadCall, "the call does not match the function"},
	{Unknown, "no rule matched"},
}

// Label says how a diagnosis was reached.
type Label string

const (
	Verified Label = "verified"
	Inferred Label = "inferred"
)

// Fact is one statement plus, when it came from the chain, the query that
// shows it.
type Fact struct {
	Text  string       `json:"text"`
	Proof *chain.Proof `json:"proof,omitempty"`
}

// Frame is one stack frame of a realm panic.
type Frame struct {
	Func string `json:"func"`
	Pkg  string `json:"pkg"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// PanicInfo is a decoded realm panic.
type PanicInfo struct {
	Message string  `json:"message"`
	Frames  []Frame `json:"frames"`
	// Whyfail is set when the message is a p/<addr>/whyfail structured panic
	// whose realm and function match the stack.
	Whyfail *Whyfail `json:"whyfail,omitempty"`
}

// Whyfail is a decoded structured panic: "<realm>: <Func>: <code>: <detail>".
type Whyfail struct {
	Realm  string `json:"realm"`
	Func   string `json:"func"`
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// Snippet is a few lines of on-chain source around a line.
type Snippet struct {
	Pkg   string       `json:"pkg"`
	File  string       `json:"file"`
	Line  int          `json:"line"`
	Lines []string     `json:"lines"`
	First int          `json:"first"`
	URL   string       `json:"url"`
	Proof *chain.Proof `json:"proof,omitempty"`
}

// CompileError is one file:line compile error.
type CompileError struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Msg  string `json:"msg"`
}

// CaseEntry is a matching entry from the on-chain casebook.
type CaseEntry struct {
	ID          int          `json:"id"`
	Signature   string       `json:"signature"`
	Explanation string       `json:"explanation"`
	Fix         string       `json:"fix"`
	Votes       int          `json:"votes"`
	Author      string       `json:"author"`
	Realm       string       `json:"realm"`
	Proof       *chain.Proof `json:"proof,omitempty"`
}

// Diagnosis is Hangover's answer.
type Diagnosis struct {
	Class       Class  `json:"class"`
	Title       string `json:"title"`
	Label       Label  `json:"label"`
	Confidence  string `json:"confidence,omitempty"` // inferred only: high | medium | low
	Explanation string `json:"explanation"`
	Fix         string `json:"fix"`
	// Command is a corrected gnokey command, when one applies.
	Command string `json:"command,omitempty"`
	// CommandNote says how the command's numbers were sized.
	CommandNote string `json:"command_note,omitempty"`

	Facts      []Fact         `json:"facts,omitempty"`
	Migrations []kb.Migration `json:"migrations,omitempty"`
	Compile    []CompileError `json:"compile_errors,omitempty"`
	Panic      *PanicInfo     `json:"panic,omitempty"`
	Source     *Snippet       `json:"source,omitempty"`
	Casebook   *CaseEntry     `json:"casebook,omitempty"`
	Input      InputSummary   `json:"input"`
	RawError   string         `json:"raw_error,omitempty"`
	Signature  string         `json:"signature,omitempty"`
}

// InputSummary echoes what was diagnosed.
type InputSummary struct {
	Origin    string `json:"origin"` // tx | output
	TxHash    string `json:"tx_hash,omitempty"`
	Height    int64  `json:"height,omitempty"`
	Network   string `json:"network,omitempty"`
	MsgType   string `json:"msg_type,omitempty"`
	PkgPath   string `json:"pkg_path,omitempty"`
	Func      string `json:"func,omitempty"`
	Caller    string `json:"caller,omitempty"`
	GasWanted int64  `json:"gas_wanted,omitempty"`
	GasUsed   int64  `json:"gas_used,omitempty"`
	GasFee    string `json:"gas_fee,omitempty"`
	Simulated bool   `json:"simulated,omitempty"`
	TxURL     string `json:"tx_url,omitempty"`
}

// Failed reports whether the diagnosis is a failure (for exit codes).
func (d Diagnosis) Failed() bool { return d.Class != Success }
