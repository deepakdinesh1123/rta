# Spool / WAL Binary Format Specification

!!! info "Planned Feature — Phase 7"
    This binary `.spool` format specification is designed for **Phase 7** and is **not yet implemented** in `v0.0.1` Alpha. See the [Roadmap](../roadmap.md#phase-7-durable-spool-wal-protocol).

## Overview

The Write-Ahead Log (WAL) / Spool format is an append-only, crash-resilient binary format designed for low-latency writes, sequential disk I/O, and unambiguous recovery boundaries.

---

## File Header Layout

Each `.spool.tmp` / `.spool` file begins with a 32-byte fixed header:

```text
+-----------------------+-----------------------+
|  Magic (4 bytes)      | Version (2 bytes)     |
|  "SPOL" (0x53504F4C)  | 0x0001                |
+-----------------------+-----------------------+
|  Header Size (2B)     | Flags (4 bytes)       |
|  0x0020 (32 bytes)    | 0x00000000            |
+-----------------------+-----------------------+
|  Created Unix Nano (8 bytes, int64, BigEndian) |
+-----------------------------------------------+
|  Segment ID Hash / Short UUID (8 bytes)       |
+-----------------------------------------------+
|  Reserved (4 bytes)   | Header CRC32 (4 bytes)|
+-----------------------------------------------+
```

---

## Record Frame Layout

Batches are appended sequentially as framed records:

```text
+-----------------------------------------------+
|  Frame Magic (4 bytes): "RECD" (0x52454344)   |
+-----------------------------------------------+
|  Payload Length (4 bytes, uint32, BigEndian)  |
+-----------------------------------------------+
|  CRC32 Checksum (4 bytes, uint32, IEEE)       |
+-----------------------------------------------+
|  Payload Type (1 byte): 0x01 = Traces, 0x02 = Metrics |
+-----------------------------------------------+
|  Flags (1 byte): Compression / Reserved       |
+-----------------------------------------------+
|  Record Count in Batch (2 bytes, uint16)      |
+-----------------------------------------------+
|  Payload Bytes (N bytes, Length-delimited)     |
|  (Standard OTLP Proto Traces/Metrics Binary)   |
+-----------------------------------------------+
```

### Fields:
1. **Frame Magic (`0x52454344`)**: Detects synchronization boundaries during crash recovery.
2. **Payload Length**: Exact byte size of the payload.
3. **CRC32 Checksum**: Computed over `Payload Bytes` using standard IEEE CRC32.
4. **Payload Type**:
   - `0x01`: OTLP `ptrace.Traces` marshaled via protobuf (`ptrace.NewProtoMarshaler().MarshalTraces(td)`).
   - `0x02`: OTLP `pmetric.Metrics` marshaled via protobuf (`pmetric.NewProtoMarshaler().MarshalMetrics(md)`).
5. **Flags**:
   - Bit 0: Reserved.
   - Bit 1: Payload compression (0 = uncompressed, 1 = Snappy framed).
6. **Record Count**: Number of spans or metric data points in this batch (allows rapid counting without deserializing the protobuf).

---

## Writing & Fsync Protocol

1. **Serialize**: The trace batch is marshaled to protobuf in user space.
2. **Buffer Framing**: The 16-byte frame header is constructed with length and CRC32.
3. **Write**: The frame header and payload are written to the file descriptor sequentially.
4. **Sync**: `file.Sync()` (`fsync(2)`) is called to flush OS kernel write buffers to disk hardware.
5. **Acknowledge**: Upon successful return of `file.Sync()`, the backend service acknowledges ingestion success.

---

## Crash Recovery & Tail Repair Algorithm

```go
func RecoverSegment(path string) (*SegmentScanResult, error) {
    f, err := os.OpenFile(path, os.O_RDWR, 0600)
    if err != nil {
        return nil, err
    }
    defer f.Close()

    // 1. Verify 32-byte header
    header, err := readAndVerifyHeader(f)
    if err != nil {
        return nil, fmt.Errorf("corrupt header: %w", err)
    }

    lastGoodOffset := int64(32)
    var validFrames int

    for {
        frameHeader, err := readFrameHeader(f)
        if err == io.EOF {
            break // Clean EOF reached
        }
        if err != nil || frameHeader.Magic != RecordMagic {
            // Partial write or torn frame detected!
            break
        }

        payload := make([]byte, frameHeader.PayloadLength)
        if _, err := io.ReadFull(f, payload); err != nil {
            // Incomplete payload (power failure during write)
            break
        }

        if crc32.ChecksumIEEE(payload) != frameHeader.CRC32 {
            // Bit rot or torn write
            break
        }

        // Frame is 100% valid
        validFrames++
        lastGoodOffset += 16 + int64(frameHeader.PayloadLength)
    }

    // 2. Truncate any uncommitted/partial trailing bytes
    if err := f.Truncate(lastGoodOffset); err != nil {
        return nil, fmt.Errorf("failed to truncate segment to last good offset: %w", err)
    }
    
    return &SegmentScanResult{
        ValidFrames: validFrames,
        TruncatedTo: lastGoodOffset,
    }, nil
}
```

