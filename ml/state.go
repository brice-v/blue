package ml

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"slices"

	"blue/borncgo/tensor"
)

// NamedTensor is one entry of a model state dictionary: a name and the tensor
// it refers to. The tensor may be a view that shares storage with a model
// parameter, so copying into it updates the model in place.
type NamedTensor struct {
	Name   string
	Tensor *Tensor
}

const (
	// stateMagic identifies a blue state archive: a named collection of tensors.
	stateMagic   = "BLUESTATE2"
	stateMagicV1 = "BLUESTATE1"
	// maxStateEntries bounds the number of tensors read from an untrusted
	// archive before the output slice is allocated.
	maxStateEntries = 1 << 16
	// maxStateNameBytes bounds a single tensor name read from an untrusted
	// archive before the name buffer is allocated.
	maxStateNameBytes = 1 << 16
)

// SaveState writes named tensors to one file. Unlike Save, which stores a
// single unnamed tensor, this keeps the names so a model can be rebuilt and
// loaded by name. All values are stored as float32 plus their dtype, so int and
// bool tensors round-trip too.
func SaveState(entries []NamedTensor, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(f, 64<<10)
	err = writeState(bw, entries)
	if err == nil {
		err = bw.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// LoadState reads a state archive written by SaveState. Tensors are loaded on
// the CPU; use CopyInto to place them into a model, which handles the device.
func LoadState(path string) ([]NamedTensor, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(f, 64<<10)
	out, err := readState(br)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return out, err
}

func writeState(w io.Writer, entries []NamedTensor) error {
	head := make([]byte, 0, len(stateMagic)+4)
	head = append(head, stateMagic...)
	head = binary.LittleEndian.AppendUint32(head, uint32(len(entries)))
	if err := writeAll(w, head); err != nil {
		return err
	}
	for _, e := range entries {
		shape := e.Tensor.Shape()
		header := make([]byte, 0, 4+len(e.Name)+1+4+8*len(shape))
		header = binary.LittleEndian.AppendUint32(header, uint32(len(e.Name)))
		header = append(header, e.Name...)
		header = append(header, uint8(e.Tensor.DType()))
		header = binary.LittleEndian.AppendUint32(header, uint32(len(shape)))
		for _, d := range shape {
			header = binary.LittleEndian.AppendUint64(header, uint64(int64(d)))
		}
		if err := writeAll(w, header); err != nil {
			return err
		}
		if err := writeRawTensorData(w, e.Tensor); err != nil {
			return err
		}
	}
	return nil
}

func readState(r io.Reader) ([]NamedTensor, error) {
	magic := make([]byte, len(stateMagic))
	if _, err := io.ReadFull(r, magic); err != nil {
		return nil, err
	}
	version := string(magic)
	if version != stateMagic && version != stateMagicV1 {
		return nil, fmt.Errorf("load_state: not a blue state file")
	}
	var count uint32
	if err := binary.Read(r, binary.LittleEndian, &count); err != nil {
		return nil, err
	}
	if count > maxStateEntries {
		return nil, fmt.Errorf("load_state: tensor count %d exceeds maximum %d", count, maxStateEntries)
	}
	out := make([]NamedTensor, count)
	for i := range out {
		var nameLen uint32
		if err := binary.Read(r, binary.LittleEndian, &nameLen); err != nil {
			return nil, err
		}
		if nameLen > maxStateNameBytes {
			return nil, fmt.Errorf("load_state: tensor name length %d exceeds maximum %d", nameLen, maxStateNameBytes)
		}
		name := make([]byte, nameLen)
		if _, err := io.ReadFull(r, name); err != nil {
			return nil, err
		}
		var dt uint8
		if err := binary.Read(r, binary.LittleEndian, &dt); err != nil {
			return nil, err
		}
		var rank uint32
		if err := binary.Read(r, binary.LittleEndian, &rank); err != nil {
			return nil, err
		}
		if rank > maxTensorRank {
			return nil, fmt.Errorf("load_state: tensor rank %d exceeds maximum %d", rank, maxTensorRank)
		}
		shape := make([]int, rank)
		for j := range shape {
			var d int64
			if err := binary.Read(r, binary.LittleEndian, &d); err != nil {
				return nil, err
			}
			shape[j] = int(d)
		}
		total, err := tensorElementCount(shape)
		if err != nil {
			return nil, err
		}
		var t *Tensor
		if version == stateMagicV1 {
			data := make([]float32, total)
			if total > 0 {
				if err := binary.Read(r, binary.LittleEndian, data); err != nil {
					return nil, err
				}
			}
			t, err = NewTensor(data, shape, DType(dt), CPU)
			if err != nil {
				return nil, err
			}
		} else {
			t, err = readRawTensorData(r, shape, total, DType(dt), CPU)
			if err != nil {
				return nil, err
			}
		}
		out[i] = NamedTensor{Name: string(name), Tensor: t}
	}
	return out, nil
}

// CopyInto copies src's elements into dst in place. Shapes must match. It is
// dtype-aware, so a float32 source can fill an int32 or bool destination.
func CopyInto(dst, src *Tensor) error {
	if !slices.Equal(dst.Shape(), src.Shape()) {
		return fmt.Errorf("copy: shape mismatch %v vs %v", dst.Shape(), src.Shape())
	}
	src = src.contig()
	if dst.dtype == src.dtype {
		dstRaw, srcRaw := dst.t.Raw(), src.t.Raw()
		switch dst.dtype {
		case Float32:
			copy(dstRaw.AsFloat32(), srcRaw.AsFloat32())
		case Float64:
			copy(dstRaw.AsFloat64(), srcRaw.AsFloat64())
		case Int32:
			copy(dstRaw.AsInt32(), srcRaw.AsInt32())
		case Int64:
			copy(dstRaw.AsInt64(), srcRaw.AsInt64())
		case Uint8:
			copy(dstRaw.AsUint8(), srcRaw.AsUint8())
		case Bool:
			copy(dstRaw.AsBool(), srcRaw.AsBool())
		default:
			return fmt.Errorf("copy: unsupported dtype %s", dst.dtype)
		}
		return nil
	}

	data := src.ContiguousData()
	raw := dst.t.Raw()
	switch raw.DType() {
	case tensor.Float32:
		copy(raw.AsFloat32(), data)
	case tensor.Float64:
		s := raw.AsFloat64()
		for i := range s {
			s[i] = float64(data[i])
		}
	case tensor.Int32:
		s := raw.AsInt32()
		for i := range s {
			s[i] = int32(data[i])
		}
	case tensor.Int64:
		s := raw.AsInt64()
		for i := range s {
			s[i] = int64(data[i])
		}
	case tensor.Uint8:
		s := raw.AsUint8()
		for i := range s {
			s[i] = uint8(data[i])
		}
	case tensor.Bool:
		s := raw.AsBool()
		for i := range s {
			s[i] = data[i] != 0
		}
	default:
		return fmt.Errorf("copy: unsupported dtype %s", raw.DType())
	}
	return nil
}
