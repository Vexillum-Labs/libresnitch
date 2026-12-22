package db

import (
	"encoding/binary"
	"io"
	"net"
	"time"
)

const (
	pcapMagic       = 0xa1b2c3d4
	pcapVersionMaj  = 2
	pcapVersionMin  = 4
	pcapSnapLen     = 65535
	pcapLinkTypeRaw = 101 // LINKTYPE_RAW (IP without link header)
)

func WritePCAP(w io.Writer, rows []ConnectionRow) error {
	if err := writePCAPHeader(w); err != nil {
		return err
	}
	for _, row := range rows {
		pkt := buildSyntheticPacket(row)
		ts := time.UnixMilli(row.TimestampMS)
		if err := writePCAPPacket(w, pkt, ts); err != nil {
			return err
		}
	}
	return nil
}

func writePCAPHeader(w io.Writer) error {
	hdr := make([]byte, 24)
	binary.LittleEndian.PutUint32(hdr[0:], pcapMagic)
	binary.LittleEndian.PutUint16(hdr[4:], pcapVersionMaj)
	binary.LittleEndian.PutUint16(hdr[6:], pcapVersionMin)
	binary.LittleEndian.PutUint32(hdr[8:], 0)  // thiszone
	binary.LittleEndian.PutUint32(hdr[12:], 0) // sigfigs
	binary.LittleEndian.PutUint32(hdr[16:], pcapSnapLen)
	binary.LittleEndian.PutUint32(hdr[20:], pcapLinkTypeRaw)
	_, err := w.Write(hdr)
	return err
}

func writePCAPPacket(w io.Writer, data []byte, ts time.Time) error {
	rec := make([]byte, 16)
	binary.LittleEndian.PutUint32(rec[0:], uint32(ts.Unix()))
	binary.LittleEndian.PutUint32(rec[4:], uint32(ts.Nanosecond()/1000))
	binary.LittleEndian.PutUint32(rec[8:], uint32(len(data)))
	binary.LittleEndian.PutUint32(rec[12:], uint32(len(data)))
	if _, err := w.Write(rec); err != nil {
		return err
	}
	_, err := w.Write(data)
	return err
}

func buildSyntheticPacket(row ConnectionRow) []byte {
	srcIP := net.ParseIP(row.SrcIP).To4()
	dstIP := net.ParseIP(row.DstIP).To4()
	if srcIP == nil {
		srcIP = net.IPv4zero.To4()
	}
	if dstIP == nil {
		dstIP = net.IPv4zero.To4()
	}

	isTCP := row.Protocol == "TCP"

	transportLen := 20 // TCP header
	if !isTCP {
		transportLen = 8 // UDP header
	}

	totalLen := 20 + transportLen // IP + transport
	pkt := make([]byte, totalLen)

	// IPv4 header
	pkt[0] = 0x45 // version 4, IHL 5
	binary.BigEndian.PutUint16(pkt[2:], uint16(totalLen))
	pkt[8] = 64 // TTL
	if isTCP {
		pkt[9] = 6 // TCP
	} else {
		pkt[9] = 17 // UDP
	}
	copy(pkt[12:16], srcIP)
	copy(pkt[16:20], dstIP)

	// IP checksum
	var csum uint32
	for i := 0; i < 20; i += 2 {
		csum += uint32(binary.BigEndian.Uint16(pkt[i:]))
	}
	for csum > 0xffff {
		csum = (csum >> 16) + (csum & 0xffff)
	}
	binary.BigEndian.PutUint16(pkt[10:], ^uint16(csum))

	transport := pkt[20:]
	binary.BigEndian.PutUint16(transport[0:], row.SrcPort)
	binary.BigEndian.PutUint16(transport[2:], row.DstPort)

	if isTCP {
		transport[12] = 0x50                              // data offset = 5 (20 bytes)
		transport[13] = 0x02                              // SYN flag
		binary.BigEndian.PutUint16(transport[14:], 65535) // window
	} else {
		binary.BigEndian.PutUint16(transport[4:], uint16(transportLen))
	}

	return pkt
}
