package script

import (
	"encoding/binary"

	"github.com/btcsuite/btcd/txscript"
)

// false if ord 1 1 type 0 content endif
// false false if ord ...
// false if false if ord ...
// false if ord false if ord ...
// false if ord 1 1 false if ord ...
// false if ord 1 1 type false if ord ...
// false if ord 1 1 type 0 false if ord ...
// false if ord 1 1 type 0 content false if ord ...
// false if ord 1 1 type 1 0 content endif
func ExtractPkScript_next(pkScript []byte) (data []byte, size uint, op, finish, ok bool) {
	size, data, isPush, isOpcode := GetOpcodeFormScript(pkScript)
	if data == nil {
		return nil, size, false, false, false
	}

	if isPush {
		return data, size, isOpcode, false, true
	}

	if data[0] == txscript.OP_ENDIF { // found
		return nil, size, true, true, true
	}
	// check invalid OP_CODE
	return nil, size, true, false, true
}

// NFTWitnessScript locates the script and control block after removing an annex.
// The returned slices alias the serialized witness.
func NFTWitnessScript(witness []byte) (script, control []byte, stackSize uint) {
	count, offset := decodeWitnessVarInt(witness)
	if count < 2 {
		return nil, nil, 0
	}

	var last [3][]byte
	for i := uint(0); i < count; i++ {
		size, prefix := decodeWitnessVarInt(witness[offset:])
		if prefix == 0 || size > uint(len(witness))-offset-prefix {
			return nil, nil, 0
		}
		offset += prefix
		last[0], last[1], last[2] = witness[offset:offset+size], last[0], last[1]
		offset += size
	}
	if offset != uint(len(witness)) {
		return nil, nil, 0
	}
	if len(last[0]) > 0 && last[0][0] == 0x50 {
		if count < 3 {
			return nil, nil, 0
		}
		return last[2], last[1], count - 3
	}
	return last[1], last[0], count - 2
}

// VerifiedTapScriptKey assumes the witness came from a block validated under
// Taproot consensus rules. Only the prevout scriptPubKey's type is used.
func VerifiedTapScriptKey(prevout, scriptSig, witness []byte) []byte {
	if len(scriptSig) != 0 || len(prevout) != 34 ||
		prevout[0] != txscript.OP_1 || prevout[1] != txscript.OP_DATA_32 {
		return nil
	}
	script, control, stackSize := NFTWitnessScript(witness)
	if len(script) <= 35 || script[0] != txscript.OP_DATA_32 ||
		script[33] != txscript.OP_CHECKSIGVERIFY || script[34] < txscript.OP_1 || script[34] > txscript.OP_8 {
		return nil
	}
	if stackSize == 0 || len(control) < 33 || len(control) > 33+32*128 ||
		(len(control)-33)%32 != 0 || control[0]&0xfe != byte(txscript.BaseLeafVersion) {
		return nil
	}

	// The prefix ends on an opcode boundary and contains no OP_SUCCESSx.
	tokenizer := txscript.MakeScriptTokenizer(0, script[35:])
	for tokenizer.Next() {
		op := tokenizer.Opcode()
		// BIP342 OP_SUCCESSx, including opcodes in unexecuted branches.
		switch {
		case op == 80, op == 98, op >= 126 && op <= 129,
			op >= 131 && op <= 134, op >= 137 && op <= 138,
			op >= 141 && op <= 142, op >= 149 && op <= 153,
			op >= 187 && op <= 254:
			return nil
		}
	}
	if tokenizer.Err() != nil {
		return nil
	}
	return script[:35]
}

func ExtractPkScriptForNFTJubilee(pkScript []byte, nfts []NFTData) []NFTData {
	length := len(pkScript)
	if length == 0 {
		return nfts
	}

	p := uint(0)
	e := uint(length)

	prefix0 := txscript.OP_TRUE
	prefix1 := txscript.OP_TRUE
	for p < e {

		// check stutter
		var stutter bool
		if prefix0 == txscript.OP_FALSE || (prefix1 == txscript.OP_FALSE && prefix0 == txscript.OP_IF) {
			stutter = true
		}

		{ // check OP_FALSE
			size, data, isPush, _ := GetOpcodeFormScript(pkScript[p:])
			if data == nil {
				break
			}
			p += size // consume OP_CODE derectly, notice: OP_FALSE is a PUSH and a OPCODE
			if !isPush || len(data) != 0 {
				// skip if not OP_FALSE
				prefix0 = txscript.OP_TRUE
				prefix1 = txscript.OP_TRUE
				continue
			}
		}

		// roll
		prefix1 = prefix0
		prefix0 = txscript.OP_FALSE

		// min envelope length: OP_IF OP_PUSH_DATA3 'ord' OP_ENDIF
		if p+6 > e {
			break
		}

		{ // check OP_IF
			size, data, isPush, isOpcode := GetOpcodeFormScript(pkScript[p:])
			if data == nil {
				break
			}
			if isPush || !isOpcode || size != 1 || data[0] != txscript.OP_IF {
				continue // skip if not OP_IF
			}
			p += size // consume OP_CODE after make sure it's "IF"
		}

		// roll
		prefix1 = prefix0
		prefix0 = txscript.OP_IF

		{ // check OP_PUSH_DATA_3 magic ord
			size, data, isPush, _ := GetOpcodeFormScript(pkScript[p:])
			if data == nil {
				break
			}
			if !isPush || len(data) != 3 || data[0] != 'o' || data[1] != 'r' || data[2] != 'd' {
				continue // skip if not 'ord'
			}
			p += size // consume OP_CODE after make sure it's "ord"
		}

		offset := p

		tags := make(map[string]bool)
		nft := NFTData{IsStutter: stutter} // value type, no heap alloc

		// reset
		prefix0 = txscript.OP_TRUE
		prefix1 = txscript.OP_TRUE

		// parse nft
		for offset < e {
			// check tag name
			dataTag, sizeTag, opTag, finishTag, okTag := ExtractPkScript_next(pkScript[offset:])
			if !okTag {
				break
			}

			offset += sizeTag // consume OP_CODE
			if finishTag {    // found
				nfts = append(nfts, nft)
				break
			}
			if dataTag == nil { // not push
				break
			}

			// body start
			if len(dataTag) == 0 { // ORDINALS_TAG_CONTENT
				for offset < e {
					data, size, op, finish, ok := ExtractPkScript_next(pkScript[offset:])
					if !ok {
						break
					}
					offset += size // consume OP_CODE
					if finish {    // found
						nfts = append(nfts, nft)
						break
					}
					if data == nil {
						break
					} else {
						if op { // is number
							if size == 1 && len(data) == 0 {
							} else {
								nft.IsPushnum = true
							}
						}
						nft.ContentBody = append(nft.ContentBody, data...)
					}
				}
				// Always restart after processing the content.
				break
			}

			if opTag { // is number, should after content check
				nft.IsPushnum = true
			}

			// other tag
			if dataTag[0]%2 == 0 && !(len(dataTag) == 1 && dataTag[0] == ORDINALS_TAG_POINTER) {
				nft.IsUnrecognizedEven = true
			}

			isDupTag := false
			tagName := string(dataTag)
			if _, ok := tags[tagName]; ok {
				isDupTag = true
				nft.IsDuplicateField = true
			}
			tags[tagName] = true

			// get tag value
			// if size == 1 && (data[0] == OP_1 || data[0] == OP_DATA_1 ) {
			data, size, op, finish, ok := ExtractPkScript_next(pkScript[offset:])
			if !ok {
				break
			}
			offset += size // consume OP_CODE
			if finish {    // found
				nft.IsIncompleteField = true
				nfts = append(nfts, nft)
				break
			}
			if data == nil {
				break
			} else {
				if op { // is number
					if size == 1 && len(data) == 0 {
					} else {
						nft.IsPushnum = true
					}
				}

				if len(dataTag) != 1 {
					continue
				}

				if !isDupTag {
					if dataTag[0] == ORDINALS_TAG_CONTENTTYPE {
						nft.ContentType = append([]byte{}, data...)

					} else if dataTag[0] == ORDINALS_TAG_CONTENTENCODING {
						nft.ContentEncoding = append([]byte{}, data...)
						nft.HasContentEncoding = true
					} else if dataTag[0] == ORDINALS_TAG_DELEGATE {
						if _, ok := GetNFTIdFromScript(data); ok {
							nft.Deligate = append([]byte{}, data...)
							nft.HasDeligate = true
						}
					} else if dataTag[0] == ORDINALS_TAG_PARENT {
						if _, ok := GetNFTIdFromScript(data); ok {
							nft.ParentsId = append(nft.ParentsId, string(data))
							nft.Parents = append(nft.Parents, data)
							nft.HasParent = true
						}
					} else if dataTag[0] == ORDINALS_TAG_METADATA {
						nft.Metadata = append([]byte{}, data...)
						nft.HasMetadata = true
					} else if dataTag[0] == ORDINALS_TAG_METAPROTOCOL {
						nft.MetaProtocol = append([]byte{}, data...)
						nft.HasMetaProtocal = true
					} else if dataTag[0] == ORDINALS_TAG_POINTER {
						nft.HasPointer = true
						for i := 8; i < len(data); i++ {
							if data[i] != 0 {
								nft.IsPointerOverflow = true
								break
							}
						}
						if !nft.IsPointerOverflow {
							var pointer [8]byte
							copy(pointer[:], data)
							nft.Pointer = binary.LittleEndian.Uint64(pointer[:])
						}
					}
				} else {
					if dataTag[0] == ORDINALS_TAG_METADATA {
						nft.Metadata = append(nft.Metadata, data...)
						nft.HasMetadata = true
					} else if dataTag[0] == ORDINALS_TAG_PARENT {
						if _, ok := GetNFTIdFromScript(data); ok {
							nft.ParentsId = append(nft.ParentsId, string(data))
							nft.Parents = append(nft.Parents, data)
							nft.HasParent = true
						}
					}
				}
			}

		} // for parse nft tags/body

		// restart
		p = offset
	}

	return nfts
}
