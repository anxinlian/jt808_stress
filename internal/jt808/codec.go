// JT808 协议模块：提供组帧、解帧、转义与常用消息体构造能力。
package jt808

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	FlagByte = 0x7e
	EscByte  = 0x7d
)

type Message struct {
	MsgID  uint16
	Attr   uint16
	Phone  [6]byte
	Serial uint16
	Body   []byte
}

func EncodePhoneBCD(digits12 string) ([6]byte, error) {
	// JT808 终端手机号固定 6 字节 BCD（12 位十进制）。
	var bcd [6]byte
	if len(digits12) != 12 {
		return bcd, fmt.Errorf("phone must have 12 digits")
	}
	raw, err := hex.DecodeString(digits12)
	if err != nil {
		return bcd, err
	}
	copy(bcd[:], raw)
	return bcd, nil
}

func MakePhoneDigits(vehicleID int) string {
	// Keep 12 decimal digits: 1 + 11-digit sequence.
	n := vehicleID % 100000000000
	return fmt.Sprintf("%012d", n+100000000000)
}

func BuildMessage(msgID uint16, phone [6]byte, serial uint16, body []byte) []byte {
	// 组帧顺序：消息头+消息体+校验 -> 转义 -> 首尾 0x7e。
	header := make([]byte, 12)
	header[0] = byte(msgID >> 8)
	header[1] = byte(msgID)

	attr := uint16(len(body)) & 0x03ff
	header[2] = byte(attr >> 8)
	header[3] = byte(attr)
	copy(header[4:10], phone[:])
	header[10] = byte(serial >> 8)
	header[11] = byte(serial)

	raw := make([]byte, 0, len(header)+len(body)+1)
	raw = append(raw, header...)
	raw = append(raw, body...)
	raw = append(raw, checksum(raw))

	escaped := escape(raw)
	frame := make([]byte, 0, len(escaped)+2)
	frame = append(frame, FlagByte)
	frame = append(frame, escaped...)
	frame = append(frame, FlagByte)
	return frame
}

func ParseFrame(frameData []byte) (Message, error) {
	// 解析时先反转义，再校验异或值，最后拆头和消息体。
	var msg Message
	data, err := unescape(frameData)
	if err != nil {
		return msg, err
	}
	if len(data) < 13 {
		return msg, errors.New("frame too short")
	}
	want := data[len(data)-1]
	got := checksum(data[:len(data)-1])
	if want != got {
		return msg, fmt.Errorf("checksum mismatch want=%02x got=%02x", want, got)
	}
	head := data[:12]
	msg.MsgID = uint16(head[0])<<8 | uint16(head[1])
	msg.Attr = uint16(head[2])<<8 | uint16(head[3])
	copy(msg.Phone[:], head[4:10])
	msg.Serial = uint16(head[10])<<8 | uint16(head[11])
	msg.Body = append([]byte(nil), data[12:len(data)-1]...)
	return msg, nil
}

func ParseCommonAck(body []byte) (ackSerial uint16, ackMsgID uint16, result byte, err error) {
	if len(body) < 5 {
		return 0, 0, 0, errors.New("common ack body too short")
	}
	ackSerial = uint16(body[0])<<8 | uint16(body[1])
	ackMsgID = uint16(body[2])<<8 | uint16(body[3])
	result = body[4]
	return ackSerial, ackMsgID, result, nil
}

func BuildRegisterBody(vehicleID int) []byte {
	// Minimal 2019-like fixed-length body with zero/default values.
	body := make([]byte, 0, 2+2+11+30+30+1)
	body = append(body, 0x00, 0x00)          // province
	body = append(body, 0x00, 0x00)          // city
	body = append(body, make([]byte, 11)...) // manufacturer id
	body = append(body, make([]byte, 30)...) // terminal model
	termID := []byte(fmt.Sprintf("T%011d", vehicleID%100000000000))
	fixedTerm := make([]byte, 30)
	copy(fixedTerm, termID)
	body = append(body, fixedTerm...)
	body = append(body, 0x00) // plate color
	// plate string omitted intentionally (empty)
	return body
}

func BuildAuthBody(vehicleID int) []byte {
	// 鉴权码使用可重复生成的模拟值，便于大规模压测。
	return []byte("auth-" + strconv.Itoa(vehicleID))
}

func BuildLocationBody(vehicleID int, seq uint64, ts string) []byte {
	// Standard core fields without extra attachments.
	alarm := uint32(0)
	status := uint32(0x00000002)
	baseLat := uint32(31123456 + (vehicleID % 5000))
	baseLng := uint32(121123456 + (vehicleID % 5000))
	step := uint32(seq % 100)
	lat := baseLat + step
	lng := baseLng + step
	alt := uint16(30 + (vehicleID % 20))
	speed := uint16(300 + (vehicleID % 30)) // 30.0km/h style value.
	direction := uint16((seq * 3) % 360)

	body := make([]byte, 0, 28)
	body = appendU32(body, alarm)
	body = appendU32(body, status)
	body = appendU32(body, lat)
	body = appendU32(body, lng)
	body = appendU16(body, alt)
	body = appendU16(body, speed)
	body = appendU16(body, direction)

	timeBCD, _ := timeToBCD(ts)
	body = append(body, timeBCD...)
	return body
}

func timeToBCD(ts string) ([]byte, error) {
	// ts must be yymmddhhmmss.
	if len(ts) != 12 {
		return nil, fmt.Errorf("invalid ts length")
	}
	if strings.ContainsFunc(ts, func(r rune) bool { return r < '0' || r > '9' }) {
		return nil, fmt.Errorf("invalid ts chars")
	}
	return hex.DecodeString(ts)
}

func appendU16(dst []byte, v uint16) []byte {
	return append(dst, byte(v>>8), byte(v))
}

func appendU32(dst []byte, v uint32) []byte {
	return append(dst, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
}

func checksum(data []byte) byte {
	var out byte
	for _, b := range data {
		out ^= b
	}
	return out
}

func escape(data []byte) []byte {
	out := make([]byte, 0, len(data))
	for _, b := range data {
		switch b {
		case 0x7d:
			out = append(out, 0x7d, 0x01)
		case 0x7e:
			out = append(out, 0x7d, 0x02)
		default:
			out = append(out, b)
		}
	}
	return out
}

func unescape(data []byte) ([]byte, error) {
	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); i++ {
		if data[i] != EscByte {
			out = append(out, data[i])
			continue
		}
		if i+1 >= len(data) {
			return nil, errors.New("invalid escape tail")
		}
		i++
		switch data[i] {
		case 0x01:
			out = append(out, 0x7d)
		case 0x02:
			out = append(out, 0x7e)
		default:
			return nil, errors.New("invalid escape value")
		}
	}
	return out, nil
}

type StreamParser struct {
	buf []byte
}

func (p *StreamParser) Feed(chunk []byte) [][]byte {
	// 处理 TCP 粘包/半包：缓存数据并按 0x7e 边界切出完整帧。
	p.buf = append(p.buf, chunk...)
	frames := make([][]byte, 0)
	for {
		start := indexByte(p.buf, FlagByte, 0)
		if start < 0 {
			p.buf = p.buf[:0]
			return frames
		}
		if start > 0 {
			p.buf = p.buf[start:]
		}
		end := indexByte(p.buf, FlagByte, 1)
		if end < 0 {
			return frames
		}
		if end == 1 {
			p.buf = p.buf[1:]
			continue
		}
		payload := append([]byte(nil), p.buf[1:end]...)
		frames = append(frames, payload)
		p.buf = p.buf[end+1:]
	}
}

func indexByte(data []byte, b byte, offset int) int {
	for i := offset; i < len(data); i++ {
		if data[i] == b {
			return i
		}
	}
	return -1
}
