package brc20

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"sync"
	"testing"

	brc20swapIndexer "fractal-indexer/api/lib/brc20_swap/indexer"
	brc20swapModel "fractal-indexer/api/lib/brc20_swap/model"
	"github.com/btcsuite/btcd/txscript"
)

func TestInscriptionBRC20SwapResultResetsPooledState(t *testing.T) {
	newObject := brc20swapIndexer.CacheContentBodyPool.New
	t.Cleanup(func() {
		brc20swapIndexer.CacheContentBodyPool = sync.Pool{New: newObject}
	})

	cleanScript := make([]byte, 35)
	cleanScript[0] = 32
	cleanScript[33] = txscript.OP_CHECKSIGVERIFY
	cleanScript[34] = txscript.OP_2
	ordinaryScript := append([]byte(nil), cleanScript...)
	ordinaryScript[33] = txscript.OP_CHECKSIG

	for _, tc := range []struct {
		name        string
		script      []byte
		nftHeight   int64
		addressType uint8
		isTransfer  bool
	}{
		{name: "ordinary mint", script: ordinaryScript},
		{name: "empty script"},
		{name: "clean mint", script: cleanScript, addressType: txscript.OP_2},
		{name: "transfer event", nftHeight: 930930, isTransfer: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Force reuse without relying on sync.Pool retaining a particular item.
			stale := &brc20swapModel.InscriptionBRC20Data{
				AddressType: txscript.OP_8, IsTransfer: true, InscriptionId: "stale",
			}
			brc20swapIndexer.CacheContentBodyPool = sync.Pool{New: func() interface{} { return stale }}
			db := sql.OpenDB(&swapRowConnector{values: []driver.Value{
				int64(940000), int64(2), tc.nftHeight, int64(3), int64(4),
				"txid", int64(0), int64(0), int64(0), []byte{}, int64(0),
				[]byte(`{"p":"brc-20","op":"mint","tick":"abcdef","amt":"1"}`),
				int64(546), "receiver", tc.script, int64(100), int64(123), int64(0), int64(3),
			}})
			defer db.Close()
			rows, err := db.QueryContext(context.Background(), "row")
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			if !rows.Next() {
				t.Fatalf("missing row: %v", rows.Err())
			}
			result, err := inscriptionBRC20SwapResultSRF(rows)
			if err != nil {
				t.Fatal(err)
			}
			data := result.(*brc20swapModel.InscriptionBRC20Data)
			if data != stale {
				t.Fatal("did not reuse seeded object")
			}
			if data.AddressType != tc.addressType || data.IsTransfer != tc.isTransfer || data.InscriptionId != "" {
				t.Fatalf("pooled state: AddressType=%d IsTransfer=%v InscriptionId=%q", data.AddressType, data.IsTransfer, data.InscriptionId)
			}
			if data.Height != 940000 || data.PkScript != "receiver" || data.Satoshi != 546 {
				t.Fatalf("scanned fields changed: %+v", data)
			}
		})
	}
}

// swapRowConnector supplies a database/sql row without an external database.
type swapRowConnector struct{ values []driver.Value }

func (c *swapRowConnector) Connect(context.Context) (driver.Conn, error) {
	return &swapRowConn{values: c.values}, nil
}
func (c *swapRowConnector) Driver() driver.Driver { return swapRowDriver{} }

type swapRowDriver struct{}

func (swapRowDriver) Open(string) (driver.Conn, error) { return nil, driver.ErrSkip }

type swapRowConn struct{ values []driver.Value }

func (*swapRowConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (*swapRowConn) Close() error                        { return nil }
func (*swapRowConn) Begin() (driver.Tx, error)           { return nil, driver.ErrSkip }
func (c *swapRowConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &swapRows{values: c.values}, nil
}

type swapRows struct{ values []driver.Value }

func (r *swapRows) Columns() []string { return make([]string, len(r.values)) }
func (*swapRows) Close() error        { return nil }
func (r *swapRows) Next(dest []driver.Value) error {
	if r.values == nil {
		return io.EOF
	}
	copy(dest, r.values)
	r.values = nil
	return nil
}
