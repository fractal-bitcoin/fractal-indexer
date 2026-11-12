package serial

import (
	"fractal-indexer/constant"
	"fractal-indexer/model"
	"fractal-indexer/rdb"
	"fractal-indexer/utils"
	"testing"

	"github.com/go-redis/redis/v8"
)

func TestPointerOutputAndVindication(t *testing.T) {
	// No parent fields are present, so the pipeline is never executed.
	previousClient := rdb.RdbClient
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"})
	rdb.RdbClient = client
	previousIDs := model.GlobalNewInscriptionsId2CreateIdxKeyMap
	t.Cleanup(func() {
		rdb.RdbClient = previousClient
		client.Close()
		model.GlobalNewInscriptionsId2CreateIdxKeyMap = previousIDs
	})
	for _, tt := range []struct {
		name   string
		data   []byte
		vout   uint32
		offset uint64
	}{
		{name: "zero extension applied", data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0}, vout: 0, offset: 1},
		{name: "overflow uses input offset", data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 1}, vout: 1},
		{name: "later overflow uses input offset", data: []byte{1, 0, 0, 0, 0, 0, 0, 0, 0, 1}, vout: 1},
		{name: "output bound uses input offset", data: []byte{20}, vout: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			model.GlobalNewInscriptionsId2CreateIdxKeyMap = make(map[string]uint64)
			// The second input starts at offset 10; a valid pointer 1 selects the first output.
			envelope := []byte{0, 0x63, 3, 'o', 'r', 'd', 1, 2, byte(len(tt.data))}
			envelope = append(envelope, tt.data...)
			envelope = append(envelope, 0x68)
			witness := append([]byte{2, byte(len(envelope))}, envelope...)
			witness = append(witness, 1, 0xc0)
			// Use input zero to verify the pointer itself triggers the curse.
			probe := model.Tx{TxIns: []model.TxIn{{ScriptWitness: witness}}}
			utils.EncodeTxNFTAfterJubilee(&probe, constant.JUBILEE_ACTIVATION_HEIGHT, nil)
			if len(probe.NewNFTDataCreated) != 1 || !probe.NewNFTDataCreated[0].IsCursed {
				t.Fatal("pointer field must trigger curse even when its value overflows")
			}
			tx := model.Tx{
				TxId: make([]byte, 32), TxInCnt: 2, TxOutCnt: 2,
				TxIns:  []model.TxIn{{InputOutpointKey: "in0"}, {InputOutpointKey: "in1", ScriptWitness: witness}},
				TxOuts: []model.TxOut{{Satoshi: 10, OutpointKey: "out0"}, {Satoshi: 10, OutpointKey: "out1"}},
			}
			utils.EncodeTxNFTAfterJubilee(&tx, constant.JUBILEE_ACTIVATION_HEIGHT, nil)
			if len(tx.NewNFTDataCreated) != 1 || !tx.NewNFTDataCreated[0].HasPointer || !tx.NewNFTDataCreated[0].IsCursed {
				t.Fatal("pointer inscription or curse lost during parsing")
			}
			block := model.Block{
				Height: constant.JUBILEE_ACTIVATION_HEIGHT,
				Txs:    []model.Tx{{TxIns: make([]model.TxIn, 1)}, tx},
				ParseData: &model.ProcessBlock{
					SpentUtxoDataMap: map[string]*model.TxoData{"in0": {Satoshi: 10}, "in1": {Satoshi: 10}},
					NewUtxoDataMap:   map[string]*model.TxoData{"out0": {}, "out1": {}},
				},
			}
			ParseBlockTxNFTsInAndOutSerial(&block)
			if len(block.ParseData.NewInscriptions) != 1 {
				t.Fatalf("inscription count = %d, want 1", len(block.ParseData.NewInscriptions))
			}
			info := block.ParseData.NewInscriptions[0]
			if info.InTxVout != tt.vout || info.CreatePoint.Offset != tt.offset {
				t.Fatalf("location = (%d, %d), want (%d, %d)", info.InTxVout, info.CreatePoint.Offset, tt.vout, tt.offset)
			}
			if info.NFTData.IsCursed || !info.NFTData.IsVindicate || !info.CreatePoint.IsVindicate {
				t.Fatal("pointer inscription must remain vindicated after Jubilee")
			}
		})
	}
}
