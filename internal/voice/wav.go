package voice

import (
	"bytes"
	"encoding/binary"
)

// EncodeWAV wraps signed 16-bit mono PCM bytes in a standard RIFF/WAVE header.
func EncodeWAV(pcmS16 []byte, sampleRate uint32, channels uint16) []byte {
	const bitsPerSample uint16 = 16
	byteRate := sampleRate * uint32(channels) * uint32(bitsPerSample/8)
	blockAlign := channels * (bitsPerSample / 8)
	dataLen := uint32(len(pcmS16))
	riffLen := 36 + dataLen

	var buf bytes.Buffer
	buf.Grow(44 + len(pcmS16))

	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, riffLen)
	buf.WriteString("WAVE")

	// fmt sub-chunk
	buf.WriteString("fmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16)) // PCM chunk size
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))  // AudioFormat = PCM
	_ = binary.Write(&buf, binary.LittleEndian, channels)
	_ = binary.Write(&buf, binary.LittleEndian, sampleRate)
	_ = binary.Write(&buf, binary.LittleEndian, byteRate)
	_ = binary.Write(&buf, binary.LittleEndian, blockAlign)
	_ = binary.Write(&buf, binary.LittleEndian, bitsPerSample)

	// data sub-chunk
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, dataLen)
	buf.Write(pcmS16)

	return buf.Bytes()
}
