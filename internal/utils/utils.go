package utils

import (
	"net"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func FileExists(fileName string) bool {
	_, err := os.Stat(fileName)
	return err == nil
}

func JoinHostPort(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func SplitDiscardEmpty(s string, sep string) []string {
	var result []string
	for s != "" {
		subStr := ""
		index := strings.Index(s, sep)
		if index == -1 {
			subStr = s
			s = ""
		} else {
			subStr = s[:index]
			s = s[index+1:]
		}

		if subStr != "" {
			result = append(result, subStr)
		}
	}
	return result
}

func SwapAndPop[T any](slice []T, index int) []T {
	if len(slice) == 0 {
		panic("slice is empty")
	}

	var zero T
	slice[index] = slice[len(slice)-1]
	slice[len(slice)-1] = zero
	return slice[:len(slice)-1]
}

func WorldTypeString(t int) string {
	switch t {
	case 0:
		return "Normal"
	case 1:
		return "Non-PvP"
	case 2:
		return "PvP-Enforced"
	default:
		return "Unknown"
	}
}

func FormatTimestamp(timestamp int) string {
	if timestamp <= 0 {
		return "Never"
	}
	return time.Unix(int64(timestamp), 0).Format("Jan 02 2006, 15:04:05 MST")
}

func FormatDurationSince(timestamp int) string {
	if timestamp <= 0 {
		return "N/A"
	}
	return time.Since(time.Unix(int64(timestamp), 0)).Truncate(time.Second).String()
}

func UTF8ToLatin1(buffer []byte) []byte {
	readPos := 0
	result := []byte{}
	for readPos < len(buffer) {
		codepoint, size := utf8.DecodeRune(buffer[readPos:])
		if codepoint != utf8.RuneError {
			readPos += size
		} else {
			readPos += utf8FindNextLeadingByte(buffer[readPos:])
		}

		if codepoint >= 0 && codepoint <= 0xFF {
			result = append(result, byte(codepoint))
		} else {
			result = append(result, '?')
		}
	}
	return result
}

func Latin1ToUTF8(buffer []byte) []byte {
	result := []byte{}
	for _, b := range buffer {
		result = utf8.AppendRune(result, rune(b))
	}
	return result
}

func utf8FindNextLeadingByte(buffer []byte) int {
	offset := 0
	for offset < len(buffer) {
		if offset > 0 && utf8.RuneStart(buffer[offset]) {
			break
		}
		offset += 1
	}
	return offset
}

func FormatAccountID(accountID int) string {
	return strconv.Itoa(accountID)
}
