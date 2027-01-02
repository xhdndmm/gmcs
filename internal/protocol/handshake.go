//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"errors"
	"fmt"
	"unicode/utf8"
)

var (
	errInvalidHandshakePacketID = errors.New("invalid handshake packet ID")
	errInvalidHandshakeAddrLen  = errors.New("invalid handshake server address length")
	errInvalidHandshakeAddrCtrl = errors.New("handshake server address contains control character")
	errInvalidHandshakeAddrUTF8 = errors.New("handshake server address is not valid UTF-8")
	errIncompleteHandshakeTail  = errors.New("incomplete handshake port or next state")
	errInvalidHandshakeState    = errors.New("invalid handshake next state or trailing data")
)

type Handshake struct {
	ProtocolVersion int32
	ServerAddress   string
	ServerPort      uint16
	NextState       int32
}

func ParseHandshake(packet []byte) (Handshake, error) {
	var handshake Handshake
	if len(packet) == 0 || packet[0] != 0 {
		return handshake, errInvalidHandshakePacketID
	}
	offset := 1
	var err error
	handshake.ProtocolVersion, offset, err = decodeVarIntAt(packet, offset)
	if err != nil {
		return handshake, fmt.Errorf("read handshake protocol version: %w", err)
	}
	addressLength, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || addressLength < 0 || addressLength > 255 || int(addressLength) > len(packet)-offset {
		return handshake, errInvalidHandshakeAddrLen
	}
	addressEnd := offset + int(addressLength)
	address := packet[offset:addressEnd]
	hasCtrl := false
	for i, b := range address {
		if b >= 0x80 {
			if !utf8.Valid(address[i:]) {
				return handshake, errInvalidHandshakeAddrUTF8
			}
			if hasCtrl {
				return handshake, errInvalidHandshakeAddrCtrl
			}
			for _, c := range address[i+1:] {
				if c < 0x20 || c == 0x7f {
					return handshake, errInvalidHandshakeAddrCtrl
				}
			}
			hasCtrl = false
			break
		}
		if b < 0x20 || b == 0x7f {
			hasCtrl = true
		}
	}
	if hasCtrl {
		return handshake, errInvalidHandshakeAddrCtrl
	}
	handshake.ServerAddress = string(address)
	offset = addressEnd
	if len(packet)-offset < 3 {
		return handshake, errIncompleteHandshakeTail
	}
	handshake.ServerPort = uint16(packet[offset])<<8 | uint16(packet[offset+1])
	offset += 2
	handshake.NextState, offset, err = decodeVarIntAt(packet, offset)
	if err != nil {
		return handshake, fmt.Errorf("read handshake next state: %w", err)
	}
	if offset != len(packet) || (handshake.NextState != 1 && handshake.NextState != 2) {
		return handshake, errInvalidHandshakeState
	}
	return handshake, nil
}

func decodeVarIntAt(data []byte, offset int) (int32, int, error) {
	if uint(offset) >= uint(len(data)) {
		return 0, offset, ErrMalformedVarInt
	}
	if b := data[offset]; b < 0x80 {
		return int32(b), offset + 1, nil
	}
	value, size, err := DecodeVarInt(data[offset:])
	if err != nil {
		return 0, offset, err
	}
	return value, offset + size, nil
}
