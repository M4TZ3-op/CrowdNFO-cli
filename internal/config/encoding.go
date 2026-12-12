package config

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unicode/utf16"
	"unicode/utf8"
)

// decodeConfigData normalizes UTF-8 and UTF-16 input (with BOM) to UTF-8.
// Windows PowerShell 5.1 writes UTF-16 by default, so this avoids a common
// setup failure.
func decodeConfigData(data []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE, 0x00, 0x00}):
		return nil, fmt.Errorf("config file is UTF-32 LE; save it as UTF-8 or UTF-16")
	case bytes.HasPrefix(data, []byte{0x00, 0x00, 0xFE, 0xFF}):
		return nil, fmt.Errorf("config file is UTF-32 BE; save it as UTF-8 or UTF-16")
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		return data[3:], nil
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		return decodeUTF16(data[2:], binary.LittleEndian)
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		return decodeUTF16(data[2:], binary.BigEndian)
	}
	if bytes.IndexByte(data, 0x00) >= 0 {
		return nil, fmt.Errorf("config file contains NUL bytes; save it as UTF-8 (UTF-16 without BOM is not supported)")
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("config file is not valid UTF-8")
	}
	return data, nil
}

func decodeUTF16(data []byte, order binary.ByteOrder) ([]byte, error) {
	if len(data)%2 != 0 {
		return nil, fmt.Errorf("config file has an odd number of UTF-16 bytes")
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = order.Uint16(data[i*2:])
	}
	return []byte(string(utf16.Decode(units))), nil
}
