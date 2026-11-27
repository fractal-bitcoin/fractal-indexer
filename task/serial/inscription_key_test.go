package serial

import (
	"bytes"
	"fractal-indexer/model"
	"fractal-indexer/rdb"
	"fractal-indexer/utils"
	"testing"

	"github.com/btcsuite/btcd/txscript"
	"github.com/go-redis/redis/v8"
)

func TestInscriptionVerifiedTapScriptKey(t *testing.T) {
	previousClient := rdb.RdbClient
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"})
	rdb.RdbClient = client
	previousIDs := model.GlobalNewInscriptionsId2CreateIdxKeyMap
	t.Cleanup(func() {
		rdb.RdbClient = previousClient
		client.Close()
		model.GlobalNewInscriptionsId2CreateIdxKeyMap = previousIDs
	})

	prefix := append([]byte{txscript.OP_DATA_32}, bytes.Repeat([]byte{0x50}, 32)...)
	prefix = append(prefix, txscript.OP_CHECKSIGVERIFY, txscript.OP_1)
	envelope := []byte{txscript.OP_0, txscript.OP_IF, 3, 'o', 'r', 'd', txscript.OP_0, 1, 0x50, txscript.OP_ENDIF}
	for _, tt := range []struct {
		name        string
		outputOp    byte
		leaf        byte
		suffix      []byte
		dustSatoshi uint64
		annex       bool
		wrongPrefix bool
		want        bool
	}{
		{name: "native tapscript with OP_SUCCESS bytes inside pushes", outputOp: txscript.OP_1, leaf: 0xc0, want: true},
		{name: "annex and odd parity", outputOp: txscript.OP_1, leaf: 0xc1, annex: true, want: true},
		{name: "v0 witness program", outputOp: txscript.OP_0, leaf: 0xc0},
		{name: "future leaf", outputOp: txscript.OP_1, leaf: 0xc2},
		{name: "OP_SUCCESS in unexecuted branch after envelope", outputOp: txscript.OP_1, leaf: 0xc0, suffix: []byte{txscript.OP_0, txscript.OP_IF, 0xbb, txscript.OP_ENDIF}},
		{name: "truncated push after envelope", outputOp: txscript.OP_1, leaf: 0xc0, suffix: []byte{txscript.OP_PUSHDATA2, 1}},
		{name: "wrong prefix", outputOp: txscript.OP_1, leaf: 0xc0, wrongPrefix: true},
		{name: "inferred taproot dust without scriptPubKey", leaf: 0xc0, dustSatoshi: 330, want: true},
		{name: "inferred taproot dust with future leaf", leaf: 0xc2, dustSatoshi: 330},
		{name: "inferred taproot dust with OP_SUCCESS", leaf: 0xc0, suffix: []byte{0xbb}, dustSatoshi: 330},
		{name: "inferred non-taproot dust", leaf: 0xc0, dustSatoshi: 294},
	} {
		t.Run(tt.name, func(t *testing.T) {
			model.GlobalNewInscriptionsId2CreateIdxKeyMap = make(map[string]uint64)
			script := append(bytes.Clone(prefix), envelope...)
			script = append(script, tt.suffix...)
			if tt.wrongPrefix {
				script[33] = txscript.OP_CHECKSIG
			}
			prevout := &model.TxoData{Satoshi: 330}
			if tt.dustSatoshi != 0 {
				prevout.Satoshi = tt.dustSatoshi
				prevout.IsStandardDustStub = true
			} else {
				prevout.PkScript = make([]byte, 34)
				prevout.PkScript[0], prevout.PkScript[1] = tt.outputOp, txscript.OP_DATA_32
			}
			control := make([]byte, 33)
			control[0] = tt.leaf
			witness := append([]byte{3, 64}, make([]byte, 64)...)
			witness = append(witness, byte(len(script)))
			witness = append(witness, script...)
			witness = append(witness, byte(len(control)))
			witness = append(witness, control...)
			if tt.annex {
				witness[0]++
				witness = append(witness, 1, 0x50)
			}

			tx := model.Tx{
				TxId:   make([]byte, 32),
				TxIns:  []model.TxIn{{InputOutpointKey: "in", ScriptWitness: witness}},
				TxOuts: []model.TxOut{{OutpointKey: "out", Satoshi: 330}},
			}
			utils.EncodeTxNFTAfterJubilee(&tx, 0, nil)
			if len(tx.NewNFTDataCreated) != 1 {
				t.Fatal("expected a parsed inscription")
			}
			nft := &tx.NewNFTDataCreated[0]
			if nft.IsKeyVerify || len(nft.TapScriptPk) != 0 {
				t.Fatal("witness parsing alone marked the key as verified")
			}

			block := model.Block{
				Txs: []model.Tx{{TxIns: make([]model.TxIn, 1)}, tx},
				ParseData: &model.ProcessBlock{
					SpentUtxoDataMap: map[string]*model.TxoData{
						"in": prevout,
					},
					NewUtxoDataMap: map[string]*model.TxoData{"out": {}},
				},
			}
			ParseBlockTxNFTsInAndOutSerial(&block)
			if prevout.IsStandardDustStub && prevout.PkScript != nil {
				t.Fatal("virtual scriptPubKey was written to the dust stub")
			}
			var wantPrefix []byte
			if tt.want {
				wantPrefix = prefix
			}
			if nft.IsKeyVerify != tt.want || !bytes.Equal(nft.TapScriptPk, wantPrefix) {
				t.Fatalf("verified = %v, key prefix = %x, want %v and %x", nft.IsKeyVerify, nft.TapScriptPk, tt.want, wantPrefix)
			}
		})
	}
}
