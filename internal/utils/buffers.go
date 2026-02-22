package utils

import (
	"encoding/binary"
)

type TReadBuffer struct {
	Buffer   []byte
	Position int
}

func (ReadBuffer *TReadBuffer) CanRead(Bytes int) bool {
	return ReadBuffer.Position+Bytes <= len(ReadBuffer.Buffer)
}

func (ReadBuffer *TReadBuffer) Overflowed() bool {
	return ReadBuffer.Position > len(ReadBuffer.Buffer)
}

func (ReadBuffer *TReadBuffer) ReadFlag() bool {
	return ReadBuffer.Read8() != 0
}

func (ReadBuffer *TReadBuffer) Read8() uint8 {
	Result := uint8(0)
	if ReadBuffer.CanRead(1) {
		Result = ReadBuffer.Buffer[ReadBuffer.Position]
	}
	ReadBuffer.Position += 1
	return Result
}

func (ReadBuffer *TReadBuffer) Read16() uint16 {
	Result := uint16(0)
	if ReadBuffer.CanRead(2) {
		Result = binary.LittleEndian.Uint16(ReadBuffer.Buffer[ReadBuffer.Position:])
	}
	ReadBuffer.Position += 2
	return Result
}

func (ReadBuffer *TReadBuffer) Read32() uint32 {
	Result := uint32(0)
	if ReadBuffer.CanRead(4) {
		Result = binary.LittleEndian.Uint32(ReadBuffer.Buffer[ReadBuffer.Position:])
	}
	ReadBuffer.Position += 4
	return Result
}

func (ReadBuffer *TReadBuffer) ReadString() string {
	Length := int(ReadBuffer.Read16())
	if Length == 0xFFFF {
		Length = int(ReadBuffer.Read32())
	}

	Result := ""
	if ReadBuffer.CanRead(Length) {
		Input := ReadBuffer.Buffer[ReadBuffer.Position:][:Length]
		Result = string(Latin1ToUTF8(Input))
	}
	ReadBuffer.Position += Length
	return Result
}

type TWriteBuffer struct {
	Buffer   []byte
	Position int
}

func (WriteBuffer *TWriteBuffer) CanWrite(Bytes int) bool {
	return (WriteBuffer.Position + Bytes) <= len(WriteBuffer.Buffer)
}

func (WriteBuffer *TWriteBuffer) Overflowed() bool {
	return WriteBuffer.Position > len(WriteBuffer.Buffer)
}

func (WriteBuffer *TWriteBuffer) WriteFlag(Value bool) {
	Value8 := uint8(0)
	if Value {
		Value8 = uint8(1)
	}
	WriteBuffer.Write8(Value8)
}

func (WriteBuffer *TWriteBuffer) Write8(Value uint8) {
	if WriteBuffer.CanWrite(1) {
		WriteBuffer.Buffer[WriteBuffer.Position] = Value
	}
	WriteBuffer.Position += 1
}

func (WriteBuffer *TWriteBuffer) Write16(Value uint16) {
	if WriteBuffer.CanWrite(2) {
		binary.LittleEndian.PutUint16(WriteBuffer.Buffer[WriteBuffer.Position:], Value)
	}
	WriteBuffer.Position += 2
}

func (WriteBuffer *TWriteBuffer) Write32(Value uint32) {
	if WriteBuffer.CanWrite(4) {
		binary.LittleEndian.PutUint32(WriteBuffer.Buffer[WriteBuffer.Position:], Value)
	}
	WriteBuffer.Position += 4
}

func (WriteBuffer *TWriteBuffer) WriteString(String string) {
	Output := UTF8ToLatin1([]byte(String))
	Length := len(Output)
	if Length < 0xFFFF {
		WriteBuffer.Write16(uint16(Length))
	} else {
		WriteBuffer.Write16(0xFFFF)
		WriteBuffer.Write32(uint32(Length))
	}

	if WriteBuffer.CanWrite(Length) {
		copy(WriteBuffer.Buffer[WriteBuffer.Position:], Output)
	}
	WriteBuffer.Position += Length
}

func (WriteBuffer *TWriteBuffer) Rewrite16(Position int, Value uint16) {
	if (Position+2) <= WriteBuffer.Position && !WriteBuffer.Overflowed() {
		binary.LittleEndian.PutUint16(WriteBuffer.Buffer[Position:], Value)
	}
}

func (WriteBuffer *TWriteBuffer) Insert32(Position int, Value uint32) {
	if Position <= WriteBuffer.Position {
		if WriteBuffer.CanWrite(4) {
			copy(WriteBuffer.Buffer[Position+4:], WriteBuffer.Buffer[Position:])
			binary.LittleEndian.PutUint32(WriteBuffer.Buffer[Position:], Value)
		}
		WriteBuffer.Position += 4
	}
}
