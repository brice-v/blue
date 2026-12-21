package ml

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"

	"blue/borncgo/tensor"
)

const (
	// Tensor file format: magic, dtype, rank, shape, then raw dtype elements in
	// row-major order.
	tensorMagic   = "BLUETNSR2"
	tensorMagicV1 = "BLUETNSR1"
	// maxTensorRank bounds the rank read from an untrusted file before the
	// shape slice is allocated.
	maxTensorRank = 32
	// maxTensorElements bounds the total number of elements accepted from an
	// untrusted file so a small header cannot request a huge allocation.
	maxTensorElements = 1 << 26
)

// tensorElementCount validates a shape read from an untrusted file and returns
// its total number of elements. It rejects negative dimensions and shapes whose
// product would overflow or exceed maxTensorElements.
func tensorElementCount(shape []int) (int, error) {
	total := int64(1)
	for _, d := range shape {
		if d < 0 {
			return 0, fmt.Errorf("load: tensor dimension %d must not be negative", d)
		}
		if d == 0 {
			total = 0
			continue
		}
		if total > int64(maxTensorElements)/int64(d) {
			return 0, fmt.Errorf("load: tensor shape %v is too large", shape)
		}
		total *= int64(d)
	}
	return int(total), nil
}

func Save(t *Tensor, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(f, 64<<10)
	err = writeTensor(bw, t)
	if err == nil {
		err = bw.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// Load reads a tensor written by Save onto the given device.
func Load(path string, device Device) (*Tensor, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	br := bufio.NewReaderSize(f, 64<<10)
	t, err := readTensor(br, device)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return t, err
}

func writeTensor(w io.Writer, t *Tensor) error {
	shape := t.Shape()
	buf := make([]byte, 0, len(tensorMagic)+1+4+8*len(shape))
	buf = append(buf, tensorMagic...)
	buf = append(buf, uint8(t.DType()))
	buf = binary.LittleEndian.AppendUint32(buf, uint32(len(shape)))
	for _, d := range shape {
		buf = binary.LittleEndian.AppendUint64(buf, uint64(int64(d)))
	}
	if err := writeAll(w, buf); err != nil {
		return err
	}
	return writeRawTensorData(w, t)
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

func writeRawTensorData(w io.Writer, t *Tensor) error {
	raw := t.ContiguousRaw()
	nbytes := t.Numel() * raw.DType().Size()
	if nbytes == 0 {
		return nil
	}
	return writeAll(w, raw.Data()[:nbytes])
}

func readRawTensorData(r io.Reader, shape []int, total int, dt DType, device Device) (*Tensor, error) {
	if !validDType(dt) {
		return nil, fmt.Errorf("load: unsupported dtype %s", dt)
	}
	be, err := backendFor(device)
	if err != nil {
		return nil, err
	}
	raw, err := tensor.NewRaw(tensor.Shape(shape), tensor.DataType(dt), be.Device())
	if err != nil {
		return nil, err
	}
	if total > 0 {
		nbytes := total * tensor.DataType(dt).Size()
		if _, err := io.ReadFull(r, raw.Data()[:nbytes]); err != nil {
			return nil, err
		}
	}
	return wrapRaw(be, raw), nil
}

func readTensor(r io.Reader, device Device) (*Tensor, error) {
	magic := make([]byte, len(tensorMagic))
	if _, err := io.ReadFull(r, magic); err != nil {
		return nil, err
	}
	version := string(magic)
	if version != tensorMagic && version != tensorMagicV1 {
		return nil, fmt.Errorf("load: not a blue tensor file")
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
		return nil, fmt.Errorf("load: tensor rank %d exceeds maximum %d", rank, maxTensorRank)
	}
	shape := make([]int, rank)
	for i := range shape {
		var d int64
		if err := binary.Read(r, binary.LittleEndian, &d); err != nil {
			return nil, err
		}
		shape[i] = int(d)
	}
	total, err := tensorElementCount(shape)
	if err != nil {
		return nil, err
	}
	if version == tensorMagicV1 {
		data := make([]float32, total)
		if total > 0 {
			if err := binary.Read(r, binary.LittleEndian, data); err != nil {
				return nil, err
			}
		}
		return NewTensor(data, shape, DType(dt), device)
	}
	return readRawTensorData(r, shape, total, DType(dt), device)
}
